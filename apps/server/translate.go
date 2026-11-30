package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type translateItem struct {
	ID      string `json:"id"`
	Speaker string `json:"speaker,omitempty"`
	Source  string `json:"source_text"`
}

type translateContextLine struct {
	ID      string `json:"id"`
	Speaker string `json:"speaker,omitempty"`
	Source  string `json:"source_text"`
	Target  string `json:"target_text,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type translateUsage struct {
	PromptTokens int
	CachedTokens int
}

func resolveSpeakerLabel(speakers []speakerProfile, id string) string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return ""
	}
	for _, sp := range speakers {
		if sp.ID == trimmed {
			if zh := strings.TrimSpace(sp.ZhName); zh != "" {
				return zh
			}
			if ja := strings.TrimSpace(sp.JaName); ja != "" {
				return ja
			}
			return trimmed
		}
	}
	return trimmed
}

func buildSegmentSystemPrompt(
	glossary string,
	ordered []cue,
	speakers []speakerProfile,
	translatedByID map[string]string,
	segStartOrd, segEndOrd int,
) (string, error) {
	const (
		prevOverlap = 25
		nextOverlap = 15
	)
	ctxStart := max(0, segStartOrd-prevOverlap)
	ctxEnd := min(len(ordered), segEndOrd+nextOverlap)

	scriptLines := make([]translateContextLine, 0, ctxEnd-ctxStart)
	for i := ctxStart; i < ctxEnd; i++ {
		src := strings.TrimSpace(ordered[i].Source)
		if src == "" {
			continue
		}
		scriptLines = append(scriptLines, translateContextLine{
			ID:      ordered[i].ID,
			Speaker: resolveSpeakerLabel(speakers, ordered[i].Speaker),
			Source:  src,
			Target:  strings.TrimSpace(translatedByID[ordered[i].ID]),
		})
	}
	scriptJSON, err := json.Marshal(scriptLines)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("你是专业的影视、歌词与对话双语字幕翻译助手。下面提供了本段完整台词/歌词上下文（按时间轴顺序，部分条目可能已含人工确认译文）。\n")
	b.WriteString("严格要求：\n")
	b.WriteString("1) 必须结合完整前后文、说话人关系、人称称谓（你/您/我/咱们）、省略主语、意象呼应与语气口吻进行翻译，避免脱离语境的孤立直译；\n")
	b.WriteString("2) 与前文已有译文及前几轮你刚翻译出的译文在称呼、术语、文风上保持高度一致；\n")
	b.WriteString("3) 每一轮仅翻译该轮用户消息中列出的条目，绝对不要输出其他条目；\n")
	b.WriteString("4) 必须仅返回一个 JSON 对象，格式为 {\"translations\": [{\"id\": \"...\", \"target_text\": \"...\"}]}，原样保留每条 id，不得漏句、合并或拆分，不要输出解释或 Markdown 代码块；\n")
	b.WriteString("5) 原文为半句或停顿省略时保持自然衔接，不要凭空脑补不存在的信息。")
	if strings.TrimSpace(glossary) != "" {
		b.WriteString("\n\n术语表（请严格优先遵循）：\n")
		b.WriteString(strings.TrimSpace(glossary))
	}
	b.WriteString("\n\n完整上下文台词（只读参考，勿整段输出）：\n")
	b.Write(scriptJSON)
	return b.String(), nil
}

func (r *jobRunner) runTranslateJob(ctx context.Context, item *job, appendLog func(string), setStage func(string, string, string), failJob func(error)) {
	cfg, err := r.store.settings()
	if err != nil {
		failJob(fmt.Errorf("读取配置失败：%w", err))
		return
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.TranslateBaseURL), "/")
	model := strings.TrimSpace(cfg.TranslateModel)
	if baseURL == "" || model == "" {
		failJob(errors.New("尚未配置翻译服务地址或模型名，请在「设置 → 自动翻译」中填写"))
		return
	}

	proj, _, err := r.store.project(item.ProjectID)
	if err != nil {
		failJob(fmt.Errorf("读取项目失败：%w", err))
		return
	}

	// Sort cues chronologically so dialogue context always follows real timeline order.
	ordered := slices.Clone(proj.Cues)
	slices.SortFunc(ordered, func(a, b cue) int {
		if c := cmp.Compare(a.DisplayStart, b.DisplayStart); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DisplayEnd, b.DisplayEnd); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})

	translatedByID := make(map[string]string, len(ordered))
	pendingIdx := make([]int, 0, len(ordered))
	for idx, c := range ordered {
		if t := strings.TrimSpace(c.Target); t != "" {
			translatedByID[c.ID] = t
		}
		if strings.TrimSpace(c.Source) == "" {
			continue
		}
		if strings.TrimSpace(c.Target) != "" && c.Review.Translation == "confirmed" {
			continue
		}
		pendingIdx = append(pendingIdx, idx)
	}
	if len(pendingIdx) == 0 {
		setStage("succeeded", "succeeded", "没有需要翻译的字幕（已确认的译文不会被覆盖）")
		return
	}

	const (
		batchSize       = 20
		batchesPerCache = 10 // 200 cues per immutable cache segment to balance full context & token limits
	)
	translatedTotal := 0
	totalBatches := (len(pendingIdx) + batchSize - 1) / batchSize
	client := &http.Client{Timeout: 120 * time.Second}

	var history []chatMessage
	for b := 0; b < totalBatches; b++ {
		if ctx.Err() != nil {
			failJob(ctx.Err())
			return
		}

		// Start a fresh append-only prefix-cached conversation every batchesPerCache batches.
		if b%batchesPerCache == 0 {
			segEndBatch := min(totalBatches, b+batchesPerCache)
			segStartOrd := pendingIdx[b*batchSize]
			segEndOrd := pendingIdx[min(len(pendingIdx), segEndBatch*batchSize)-1] + 1
			sysPrompt, err := buildSegmentSystemPrompt(cfg.TranslateGlossary, ordered, proj.Speakers, translatedByID, segStartOrd, segEndOrd)
			if err != nil {
				failJob(fmt.Errorf("构建翻译上下文失败：%w", err))
				return
			}
			history = []chatMessage{{Role: "system", Content: sysPrompt}}
		}

		start := b * batchSize
		end := min(len(pendingIdx), start+batchSize)
		batchIndices := pendingIdx[start:end]
		batch := make([]translateItem, 0, len(batchIndices))
		for _, ordIdx := range batchIndices {
			c := ordered[ordIdx]
			batch = append(batch, translateItem{
				ID:      c.ID,
				Speaker: resolveSpeakerLabel(proj.Speakers, c.Speaker),
				Source:  c.Source,
			})
		}

		item.Progress = max(5, b*100/totalBatches)
		setStage("running", "translate", fmt.Sprintf("正在翻译第 %d / %d 批（前缀缓存连续上下文，共 %d 句）…", b+1, totalBatches, len(pendingIdx)))

		userMsg, err := formatBatchUserMessage(batch)
		if err != nil {
			failJob(err)
			return
		}
		reqMessages := append(slices.Clone(history), chatMessage{Role: "user", Content: userMsg})

		results, rawResp, usage, err := callTranslateMessages(ctx, client, baseURL, cfg.TranslateAPIKey, model, reqMessages, batch)
		if usage.PromptTokens > 0 {
			hitPct := 0
			if usage.CachedTokens > 0 {
				hitPct = usage.CachedTokens * 100 / usage.PromptTokens
			}
			appendLog(fmt.Sprintf("[batch %d/%d] prompt_tokens=%d cached_tokens=%d (%d%%)", b+1, totalBatches, usage.PromptTokens, usage.CachedTokens, hitPct))
		}
		if rawResp != "" {
			appendLog(fmt.Sprintf("[batch %d/%d] %s", b+1, totalBatches, rawResp))
		}
		if err != nil {
			failJob(fmt.Errorf("第 %d 批翻译失败（已完成 %d 句已保存）：%w", b+1, translatedTotal, err))
			return
		}

		// Append exact user/assistant turn to keep the leading prefix byte-for-byte identical for the next batch's KV cache.
		history = append(history,
			chatMessage{Role: "user", Content: userMsg},
			chatMessage{Role: "assistant", Content: rawResp},
		)

		// Automatic single retry for any cues skipped by the model, reusing the exact same cached prefix.
		missing := make([]translateItem, 0)
		for _, it := range batch {
			if _, ok := results[it.ID]; !ok {
				missing = append(missing, it)
			}
		}
		if len(missing) > 0 && len(missing) < len(batch) && ctx.Err() == nil {
			retryMsg, _ := formatBatchUserMessage(missing)
			retryReq := append(slices.Clone(history), chatMessage{Role: "user", Content: retryMsg})
			retryRes, retryRaw, retryUsage, retryErr := callTranslateMessages(ctx, client, baseURL, cfg.TranslateAPIKey, model, retryReq, missing)
			if retryUsage.PromptTokens > 0 {
				appendLog(fmt.Sprintf("[batch %d/%d retry] prompt_tokens=%d cached_tokens=%d", b+1, totalBatches, retryUsage.PromptTokens, retryUsage.CachedTokens))
			}
			if retryRaw != "" {
				appendLog(fmt.Sprintf("[batch %d/%d retry %d missing] %s", b+1, totalBatches, len(missing), retryRaw))
			}
			if retryErr == nil {
				for id, text := range retryRes {
					results[id] = text
				}
				history = append(history,
					chatMessage{Role: "user", Content: retryMsg},
					chatMessage{Role: "assistant", Content: retryRaw},
				)
			}
		}

		// Update live map for any subsequent segment boundary.
		for id, text := range results {
			if strings.TrimSpace(text) != "" {
				translatedByID[id] = strings.TrimSpace(text)
			}
		}

		// Save after every batch so partial progress is never lost.
		latest, _, err := r.store.project(proj.ID)
		if err != nil {
			failJob(fmt.Errorf("刷新项目失败：%w", err))
			return
		}
		applied := 0
		for i := range latest.Cues {
			if translated, ok := results[latest.Cues[i].ID]; ok {
				if strings.TrimSpace(latest.Cues[i].Target) != "" && latest.Cues[i].Review.Translation == "confirmed" {
					continue
				}
				latest.Cues[i].Target = translated
				latest.Cues[i].Review.Translation = "pending"
				applied++
			}
		}
		if applied > 0 {
			latest.Revision++
			ok, err := r.store.update(latest)
			if err != nil || !ok {
				failJob(errors.New("写入译文时项目发生并发更新，请保存后重试"))
				return
			}
			translatedTotal += applied
		}
	}

	setStage("succeeded", "succeeded", fmt.Sprintf("翻译完成，共写入 %d 条待复核中文译文", translatedTotal))
}

func formatBatchUserMessage(batch []translateItem) (string, error) {
	payload, err := json.Marshal(batch)
	if err != nil {
		return "", err
	}
	return "请翻译以下待翻条目（结合完整上下文和前文已翻译文，仅返回这些 id 的 JSON）：\n" + string(payload), nil
}

func callTranslateMessages(
	ctx context.Context,
	client *http.Client,
	baseURL, apiKey, model string,
	messages []chatMessage,
	batch []translateItem,
) (map[string]string, string, translateUsage, error) {
	reqBody := map[string]any{
		"model":       model,
		"temperature": 0.2,
		"messages":    messages,
	}
	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", translateUsage{}, err
	}

	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, "", translateUsage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", translateUsage{}, err
	}
	defer resp.Body.Close()
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", translateUsage{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, string(bodyBytes), translateUsage{}, fmt.Errorf("翻译接口返回 HTTP %d", resp.StatusCode)
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens        int `json:"prompt_tokens"`
			PromptCacheHit      int `json:"prompt_cache_hit_tokens"`
			PromptTokensDetails struct {
				CachedTokens int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(bodyBytes, &completion); err != nil || len(completion.Choices) == 0 {
		return nil, string(bodyBytes), translateUsage{}, errors.New("无法解析翻译接口响应")
	}

	cached := completion.Usage.PromptTokensDetails.CachedTokens
	if cached == 0 {
		cached = completion.Usage.PromptCacheHit
	}
	usage := translateUsage{
		PromptTokens: completion.Usage.PromptTokens,
		CachedTokens: cached,
	}

	content := strings.TrimSpace(completion.Choices[0].Message.Content)
	parsed, err := parseTranslationJSON(content, batch)
	return parsed, content, usage, err
}

func parseTranslationJSON(content string, batch []translateItem) (map[string]string, error) {
	cleaned := strings.TrimSpace(content)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.Index(cleaned, "\n"); idx != -1 {
			cleaned = cleaned[idx+1:]
		}
		cleaned = strings.TrimSuffix(strings.TrimSpace(cleaned), "```")
		cleaned = strings.TrimSpace(cleaned)
	}

	var items []struct {
		ID     string `json:"id"`
		Target string `json:"target_text"`
	}
	var wrapper struct {
		Translations []struct {
			ID     string `json:"id"`
			Target string `json:"target_text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal([]byte(cleaned), &wrapper); err == nil && len(wrapper.Translations) > 0 {
		items = wrapper.Translations
	} else if err := json.Unmarshal([]byte(cleaned), &items); err != nil {
		return nil, fmt.Errorf("模型未返回合法的 JSON 翻译结构：%w", err)
	}

	expected := make(map[string]bool, len(batch))
	for _, b := range batch {
		expected[b.ID] = true
	}
	out := make(map[string]string, len(items))
	for _, item := range items {
		if !expected[item.ID] {
			continue
		}
		out[item.ID] = strings.TrimSpace(item.Target)
	}
	if len(out) == 0 {
		return nil, errors.New("模型返回结果未匹配到任何有效的字幕 ID")
	}
	return out, nil
}
