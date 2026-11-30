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
	Speaker string `json:"speaker,omitempty"`
	Source  string `json:"source_text"`
	Target  string `json:"target_text,omitempty"`
}

type translatePayload struct {
	PrevContext []translateContextLine `json:"prev_context,omitempty"`
	Items       []translateItem        `json:"items"`
	NextContext []translateContextLine `json:"next_context,omitempty"`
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

func buildContextWindow(
	ordered []cue,
	speakers []speakerProfile,
	translatedByID map[string]string,
	firstIdx, lastIdx, prevLimit, nextLimit int,
) ([]translateContextLine, []translateContextLine) {
	prev := make([]translateContextLine, 0, prevLimit)
	for i := firstIdx - 1; i >= 0 && len(prev) < prevLimit; i-- {
		src := strings.TrimSpace(ordered[i].Source)
		if src == "" {
			continue
		}
		prev = append(prev, translateContextLine{
			Speaker: resolveSpeakerLabel(speakers, ordered[i].Speaker),
			Source:  src,
			Target:  strings.TrimSpace(translatedByID[ordered[i].ID]),
		})
	}
	slices.Reverse(prev)

	next := make([]translateContextLine, 0, nextLimit)
	for i := lastIdx + 1; i < len(ordered) && len(next) < nextLimit; i++ {
		src := strings.TrimSpace(ordered[i].Source)
		if src == "" {
			continue
		}
		next = append(next, translateContextLine{
			Speaker: resolveSpeakerLabel(speakers, ordered[i].Speaker),
			Source:  src,
			Target:  strings.TrimSpace(translatedByID[ordered[i].ID]),
		})
	}
	return prev, next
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
		batchSize         = 20
		prevContextWindow = 25
		nextContextWindow = 15
	)
	translatedTotal := 0
	totalBatches := (len(pendingIdx) + batchSize - 1) / batchSize
	client := &http.Client{Timeout: 120 * time.Second}

	for b := 0; b < totalBatches; b++ {
		if ctx.Err() != nil {
			failJob(ctx.Err())
			return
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

		prevCtx, nextCtx := buildContextWindow(
			ordered,
			proj.Speakers,
			translatedByID,
			batchIndices[0],
			batchIndices[len(batchIndices)-1],
			prevContextWindow,
			nextContextWindow,
		)

		item.Progress = max(5, b*100/totalBatches)
		setStage("running", "translate", fmt.Sprintf("正在翻译第 %d / %d 批（带上下文，共 %d 句）…", b+1, totalBatches, len(pendingIdx)))

		results, rawResp, err := callTranslateBatch(ctx, client, baseURL, cfg.TranslateAPIKey, model, cfg.TranslateGlossary, prevCtx, batch, nextCtx)
		if rawResp != "" {
			appendLog(fmt.Sprintf("[batch %d/%d] %s", b+1, totalBatches, rawResp))
		}
		if err != nil {
			failJob(fmt.Errorf("第 %d 批翻译失败（已完成 %d 句已保存）：%w", b+1, translatedTotal, err))
			return
		}

		// Automatic single retry for any cues skipped by the model in this batch.
		missing := make([]translateItem, 0)
		for _, it := range batch {
			if _, ok := results[it.ID]; !ok {
				missing = append(missing, it)
			}
		}
		if len(missing) > 0 && len(missing) < len(batch) && ctx.Err() == nil {
			retryRes, retryRaw, retryErr := callTranslateBatch(ctx, client, baseURL, cfg.TranslateAPIKey, model, cfg.TranslateGlossary, prevCtx, missing, nextCtx)
			if retryRaw != "" {
				appendLog(fmt.Sprintf("[batch %d/%d retry %d missing] %s", b+1, totalBatches, len(missing), retryRaw))
			}
			if retryErr == nil {
				for id, text := range retryRes {
					results[id] = text
				}
			}
		}

		// Update live context map so the next batch sees freshly translated prev_context.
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

func callTranslateBatch(
	ctx context.Context,
	client *http.Client,
	baseURL, apiKey, model, glossary string,
	prevContext []translateContextLine,
	batch []translateItem,
	nextContext []translateContextLine,
) (map[string]string, string, error) {
	systemPrompt := "你是专业的影视与对话双语字幕翻译助手。请根据完整上下文，将输入 JSON 中 items 数组的每条 source_text 翻译为自然、符合对话语境的简体中文。\n" +
		"严格要求：\n" +
		"1) 必须结合 prev_context（前文及已有译文）、items 内部前后句以及 next_context（后文）理解说话人关系、人称称谓（你/您/我/咱们）、省略主语、指代和语气口吻，避免脱离对话语境的孤立直译；\n" +
		"2) 与 prev_context 中已有译文的称呼、术语和语气保持连贯一致；\n" +
		"3) 仅翻译 items 中的条目，绝对不要将 prev_context 或 next_context 放入输出；\n" +
		"4) 必须仅返回一个 JSON 对象，格式为 {\"translations\": [{\"id\": \"...\", \"target_text\": \"...\"}]}，原样保留每条 id，不得漏句、合并或拆分，不要输出任何解释或 Markdown 代码块；\n" +
		"5) 原文为半句或停顿省略时保持自然衔接，不要凭空脑补不存在的信息。"
	if strings.TrimSpace(glossary) != "" {
		systemPrompt += "\n术语表（请严格优先遵循）：\n" + strings.TrimSpace(glossary)
	}

	userPayload, err := json.Marshal(translatePayload{
		PrevContext: prevContext,
		Items:       batch,
		NextContext: nextContext,
	})
	if err != nil {
		return nil, "", err
	}

	reqBody := map[string]any{
		"model":       model,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": string(userPayload)},
		},
	}
	encoded, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", err
	}

	endpoint := baseURL
	if !strings.HasSuffix(endpoint, "/chat/completions") {
		endpoint += "/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, string(bodyBytes), fmt.Errorf("翻译接口返回 HTTP %d", resp.StatusCode)
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(bodyBytes, &completion); err != nil || len(completion.Choices) == 0 {
		return nil, string(bodyBytes), errors.New("无法解析翻译接口响应")
	}

	content := strings.TrimSpace(completion.Choices[0].Message.Content)
	parsed, err := parseTranslationJSON(content, batch)
	return parsed, content, err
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
