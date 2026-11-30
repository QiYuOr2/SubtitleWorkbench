package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type translateItem struct {
	ID      string `json:"id"`
	Speaker string `json:"speaker,omitempty"`
	Source  string `json:"source_text"`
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

	pending := make([]translateItem, 0, len(proj.Cues))
	for _, c := range proj.Cues {
		if strings.TrimSpace(c.Source) == "" {
			continue
		}
		if strings.TrimSpace(c.Target) != "" && c.Review.Translation == "confirmed" {
			continue
		}
		pending = append(pending, translateItem{
			ID:      c.ID,
			Speaker: c.Speaker,
			Source:  c.Source,
		})
	}
	if len(pending) == 0 {
		setStage("succeeded", "succeeded", "没有需要翻译的字幕（已确认的译文不会被覆盖）")
		return
	}

	const batchSize = 20
	translatedTotal := 0
	totalBatches := (len(pending) + batchSize - 1) / batchSize
	client := &http.Client{Timeout: 120 * time.Second}

	for b := 0; b < totalBatches; b++ {
		if ctx.Err() != nil {
			failJob(ctx.Err())
			return
		}
		start := b * batchSize
		end := min(len(pending), start+batchSize)
		batch := pending[start:end]
		item.Progress = max(5, b*100/totalBatches)
		setStage("running", "translate", fmt.Sprintf("正在翻译第 %d / %d 批（共 %d 句）…", b+1, totalBatches, len(pending)))

		results, rawResp, err := callTranslateBatch(ctx, client, baseURL, cfg.TranslateAPIKey, model, cfg.TranslateGlossary, batch)
		if rawResp != "" {
			appendLog(fmt.Sprintf("[batch %d/%d] %s", b+1, totalBatches, rawResp))
		}
		if err != nil {
			failJob(fmt.Errorf("第 %d 批翻译失败（已完成 %d 句已保存）：%w", b+1, translatedTotal, err))
			return
		}

		// Save after every batch so partial progress is never lost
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
	batch []translateItem,
) (map[string]string, string, error) {
	systemPrompt := "你是专业的影视双语字幕翻译助手。请将输入 JSON 数组中的每条 source_text 翻译为自然、简洁的简体中文。" +
		"严格要求：1) 必须仅返回一个 JSON 对象，格式为 {\"translations\": [{\"id\": \"...\", \"target_text\": \"...\"}]}；" +
		"2) 必须原样保留每条的 id，不得漏句、合并或拆分；3) 不要输出任何解释或 Markdown 代码块；4) 原文不完整时保留省略，不要脑补。"
	if strings.TrimSpace(glossary) != "" {
		systemPrompt += "\n术语表（请优先遵循）：\n" + strings.TrimSpace(glossary)
	}

	userPayload, err := json.Marshal(batch)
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
