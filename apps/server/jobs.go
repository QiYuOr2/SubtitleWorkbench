package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

const fasterWhisperPythonScript = `import json, sys
from faster_whisper import WhisperModel

wav_path, model_dir, language, device, compute_type, out_path = sys.argv[1:7]
model = WhisperModel(model_dir, device=device, compute_type=compute_type)
lang_arg = None if language in ("", "auto") else language
segments, info = model.transcribe(wav_path, language=lang_arg, beam_size=5, vad_filter=True)
result = {
    "language": getattr(info, "language", language),
    "segments": [
        {"start": float(seg.start), "end": float(seg.end), "text": (seg.text or "").strip()}
        for seg in segments
        if (seg.text or "").strip()
    ],
}
with open(out_path, "w", encoding="utf-8") as fh:
    json.dump(result, fh, ensure_ascii=False, indent=2)
`

type jobRunner struct {
	store   store
	dataDir string
	queue   chan string
	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

func newJobRunner(s store, dataDir string) *jobRunner {
	r := &jobRunner{
		store:   s,
		dataDir: dataDir,
		queue:   make(chan string, 32),
		cancels: make(map[string]context.CancelFunc),
	}
	go r.worker()
	return r
}

func (r *jobRunner) enqueue(projectID, kind string) (job, error) {
	if kind != "transcribe" && kind != "translate" && kind != "burn" && kind != "proxy" {
		return job{}, errors.New("不支持的任务类型")
	}
	if _, _, err := r.store.project(projectID); err != nil {
		return job{}, err
	}
	ts := now()
	item := job{
		ID:        randomID(),
		ProjectID: projectID,
		Kind:      kind,
		Status:    "queued",
		Stage:     "queued",
		Message:   "已加入任务队列，等待执行",
		Log:       "",
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	if err := r.store.createJob(item); err != nil {
		return job{}, err
	}
	r.queue <- item.ID
	return item, nil
}

func (r *jobRunner) cancel(jobID string) (job, error) {
	item, err := r.store.getJob(jobID)
	if err != nil {
		return job{}, err
	}
	if item.Status == "succeeded" || item.Status == "failed" || item.Status == "cancelled" || item.Status == "interrupted" {
		return item, nil
	}
	r.mu.Lock()
	cancelFn := r.cancels[jobID]
	r.mu.Unlock()
	if cancelFn != nil {
		item.Status = "cancelling"
		item.Stage = "cancelling"
		item.Message = "正在取消任务并终止子进程…"
		_ = r.store.updateJob(item)
		cancelFn()
		return item, nil
	}
	item.Status = "cancelled"
	item.Stage = "cancelled"
	item.Message = "任务已取消"
	_ = r.store.updateJob(item)
	return item, nil
}

func (r *jobRunner) worker() {
	for jobID := range r.queue {
		r.runJob(jobID)
	}
}

func (r *jobRunner) runJob(jobID string) {
	item, err := r.store.getJob(jobID)
	if err != nil || item.Status == "cancelled" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.cancels[jobID] = cancel
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.cancels, jobID)
		r.mu.Unlock()
	}()

	var logBuf strings.Builder
	appendLog := func(line string) {
		if strings.TrimSpace(line) == "" {
			return
		}
		if logBuf.Len() > 0 {
			logBuf.WriteByte('\n')
		}
		logBuf.WriteString(strings.TrimSpace(line))
		text := logBuf.String()
		if len(text) > 16000 {
			text = text[len(text)-16000:]
		}
		item.Log = text
	}
	setStage := func(status, stage, message string) {
		item.Status = status
		item.Stage = stage
		item.Message = message
		_ = r.store.updateJob(item)
	}

	failJob := func(err error) {
		if errors.Is(ctx.Err(), context.Canceled) {
			setStage("cancelled", "cancelled", "任务已取消")
			return
		}
		appendLog(err.Error())
		setStage("failed", "failed", err.Error())
	}

	if item.Kind == "translate" {
		r.runTranslateJob(ctx, &item, appendLog, setStage, failJob)
		return
	}
	if item.Kind == "burn" {
		r.runBurnJob(ctx, &item, appendLog, setStage, failJob)
		return
	}
	if item.Kind == "proxy" {
		r.runProxyJob(ctx, &item, appendLog, setStage, failJob)
		return
	}

	cfg, err := r.store.settings()
	if err != nil {
		failJob(fmt.Errorf("读取配置失败：%w", err))
		return
	}
	proj, mediaPath, err := r.store.project(item.ProjectID)
	if err != nil {
		failJob(fmt.Errorf("读取项目失败：%w", err))
		return
	}

	workDir := filepath.Join(r.dataDir, "projects", proj.ID, "artifacts")
	if err := os.MkdirAll(workDir, 0700); err != nil {
		failJob(fmt.Errorf("创建工作目录失败：%w", err))
		return
	}

	// Stage 1: Extract 16kHz mono WAV
	setStage("running", "extract_audio", "正在提取 16kHz 单声道识别音轨…")
	ffmpegPath, err := toolPath("ffmpeg", cfg.FFmpeg)
	if err != nil {
		failJob(errors.New("找不到 FFmpeg，请在设置页配置 FFmpeg 路径"))
		return
	}
	wavPath := filepath.Join(workDir, "audio_16k.wav")
	out, err := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", mediaPath, "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wavPath,
	).CombinedOutput()
	appendLog(string(out))
	if err != nil {
		failJob(fmt.Errorf("提取音轨失败：%w", err))
		return
	}

	// Stage 2: Run ASR engine
	setStage("running", "transcribe", "正在识别原文（细粒度进度不可用，请耐心等待）…")
	if strings.TrimSpace(cfg.ASRModelDir) == "" {
		failJob(errors.New("尚未配置本地 Whisper 模型目录，请在设置页选择模型目录"))
		return
	}
	jsonOutPath := filepath.Join(workDir, "asr_output.json")
	if cfg.ASREngine == "faster-whisper-python" {
		pyPath, err := toolPath("python", cfg.ASRPython)
		if err != nil {
			failJob(errors.New("找不到 Python 解释器，请在设置页配置 faster-whisper 所在 Python 路径"))
			return
		}
		pyModelDir, err := resolveDirectModelDir(cfg.ASRModelDir)
		if err != nil {
			failJob(err)
			return
		}
		out, err = exec.CommandContext(ctx, pyPath, "-c", fasterWhisperPythonScript,
			wavPath, pyModelDir, cfg.ASRLanguage, cfg.ASRDevice, cfg.ASRComputeType, jsonOutPath,
		).CombinedOutput()
		appendLog(string(out))
		if err != nil {
			failJob(fmt.Errorf("faster-whisper Python 识别失败：%w", err))
			return
		}
	} else {
		xxlPath, err := toolPath("faster-whisper-xxl", cfg.ASRXXLPath)
		if err != nil {
			failJob(errors.New("找不到 Faster-Whisper-XXL 可执行程序，请在设置页配置路径"))
			return
		}
		modelDir, modelName, err := resolveXXLModelArgs(cfg.ASRModelDir)
		if err != nil {
			failJob(err)
			return
		}
		appendLog(fmt.Sprintf("Using Faster-Whisper-XXL model=%s model_dir=%s", modelName, modelDir))
		args := []string{
			wavPath,
			"--model", modelName,
			"--model_dir", modelDir,
			"--output_format", "json",
			"--output_dir", workDir,
			"--device", cfg.ASRDevice,
			"--compute_type", cfg.ASRComputeType,
		}
		if cfg.ASRLanguage != "" && cfg.ASRLanguage != "auto" {
			args = append(args, "--language", cfg.ASRLanguage)
		}
		if cfg.ASRDiarize != "" {
			args = append(args, "--diarize", cfg.ASRDiarize)
		}
		// XXL writes <wavBase>.json in output_dir; remove any stale output first
		jsonOutPath = filepath.Join(workDir, "audio_16k.json")
		_ = os.Remove(jsonOutPath)
		out, err = exec.CommandContext(ctx, xxlPath, args...).CombinedOutput()
		appendLog(string(out))
		if err != nil {
			// Faster-Whisper-XXL on Windows/CUDA can crash with 0xc0000409 during teardown after writing valid subtitles
			if info, statErr := os.Stat(jsonOutPath); statErr == nil && info.Size() > 0 && ctx.Err() == nil {
				appendLog(fmt.Sprintf("提示：Faster-Whisper-XXL 退出阶段返回异常状态 (%v)，但已检测到有效识别结果文件，继续导入。", err))
			} else {
				failJob(fmt.Errorf("Faster-Whisper-XXL 识别失败：%w", err))
				return
			}
		}
	}

	// Stage 3: Parse segments and merge into project while preserving locked cues
	setStage("validating", "apply_cues", "正在解析识别结果并写入字幕草稿…")
	rawJSON, err := os.ReadFile(jsonOutPath)
	if err != nil {
		failJob(fmt.Errorf("无法读取识别结果文件：%w", err))
		return
	}
	generated, err := parseASRSegments(rawJSON, proj.Media.DurationMS)
	if err != nil {
		failJob(err)
		return
	}

	latestProj, _, err := r.store.project(proj.ID)
	if err != nil {
		failJob(fmt.Errorf("刷新项目失败：%w", err))
		return
	}
	latestProj.Cues = mergeTranscribedCues(latestProj.Cues, generated)
	latestProj.Speakers = mergeDiscoveredSpeakers(latestProj.Speakers, generated)
	latestProj.Revision++
	updated, err := r.store.update(latestProj)
	if err != nil || !updated {
		failJob(errors.New("写入识别结果时项目发生并发更新，请重试"))
		return
	}
	setStage("succeeded", "succeeded", fmt.Sprintf("识别完成，已生成 %d 条待复核字幕（已锁定字幕已保留）", len(generated)))
}

func parseASRSegments(data []byte, maxDurationMS int64) ([]cue, error) {
	var payload struct {
		Segments []struct {
			Start   float64 `json:"start"`
			End     float64 `json:"end"`
			Text    string  `json:"text"`
			Speaker string  `json:"speaker"`
		} `json:"segments"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("无法解析识别输出 JSON：%w", err)
	}
	result := make([]cue, 0, len(payload.Segments))
	for _, seg := range payload.Segments {
		text := strings.TrimSpace(seg.Text)
		if text == "" {
			continue
		}
		startMS := max(0, int64(math.Round(seg.Start*1000)))
		endMS := int64(math.Round(seg.End * 1000))
		if maxDurationMS > 0 && endMS > maxDurationMS {
			endMS = maxDurationMS
		}
		if endMS <= startMS {
			endMS = startMS + 100
		}
		result = append(result, cue{
			ID:           randomID(),
			SpeechStart:  startMS,
			SpeechEnd:    endMS,
			DisplayStart: startMS,
			DisplayEnd:   endMS,
			Source:       text,
			Target:       "",
			Speaker:      strings.TrimSpace(seg.Speaker),
			Locked:       false,
			Review:       review{Source: "pending", Translation: "pending", Speaker: "pending"},
		})
	}
	if len(result) == 0 {
		return nil, errors.New("识别完成但未检测到有效语音台词")
	}
	return result, nil
}

func mergeTranscribedCues(existing, generated []cue) []cue {
	merged := make([]cue, 0, len(existing)+len(generated))
	for _, item := range existing {
		if item.Locked {
			merged = append(merged, item)
		}
	}
	merged = append(merged, generated...)
	slices.SortFunc(merged, func(a, b cue) int {
		if c := cmp.Compare(a.DisplayStart, b.DisplayStart); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return merged
}

func hasModelFiles(dir string) bool {
	if info, err := os.Stat(filepath.Join(dir, "model.bin")); err == nil && info.Mode().IsRegular() {
		return true
	}
	return false
}

func resolveDirectModelDir(configured string) (string, error) {
	if hasModelFiles(configured) {
		return configured, nil
	}
	entries, err := os.ReadDir(configured)
	if err != nil {
		return "", fmt.Errorf("无法读取模型目录：%w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			sub := filepath.Join(configured, entry.Name())
			if hasModelFiles(sub) {
				return sub, nil
			}
		}
	}
	return "", errors.New("所选目录及其一级子目录中未找到 model.bin，请选择包含 Whisper 模型的目录")
}

func resolveXXLModelArgs(configured string) (modelDir string, modelName string, err error) {
	direct, err := resolveDirectModelDir(configured)
	if err != nil {
		return "", "", err
	}
	modelDir = filepath.Dir(direct)
	base := filepath.Base(direct)
	modelName = strings.TrimPrefix(base, "faster-whisper-")
	if modelName == "" {
		modelName = base
	}
	return modelDir, modelName, nil
}

func mergeDiscoveredSpeakers(existing []speakerProfile, generated []cue) []speakerProfile {
	palette := []string{"#93C5FD", "#FDA4AF", "#86EFAC", "#FDE047", "#C4B5FD", "#FDBA74"}
	seen := make(map[string]bool, len(existing))
	out := slices.Clone(existing)
	for _, sp := range out {
		seen[sp.ID] = true
	}
	for _, item := range generated {
		id := strings.TrimSpace(item.Speaker)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, speakerProfile{
			ID:     id,
			ZhName: id,
			JaName: id,
			Color:  palette[len(out)%len(palette)],
		})
	}
	return out
}
