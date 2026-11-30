package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const fasterWhisperPythonScript = `import json, sys
from faster_whisper import WhisperModel

wav_path, model_dir, language, device, compute_type, out_path = sys.argv[1:7]
model = WhisperModel(model_dir, device=device, compute_type=compute_type)
lang_arg = None if language in ("", "auto") else language
segments, info = model.transcribe(wav_path, language=lang_arg, beam_size=5, vad_filter=True, vad_parameters=dict(threshold=0.35, min_silence_duration_ms=400, speech_pad_ms=250), condition_on_previous_text=False)
result = {
    "language": getattr(info, "language", language),
    "segments": [
        {"start": float(seg.start), "end": float(seg.end), "text": (seg.text or "").strip()}
        for seg in (lambda it: [print(f"[{seg.start:.3f} --> {seg.end:.3f}]", flush=True) or seg for seg in it])(segments)
        if (seg.text or "").strip()
    ],
}
with open(out_path, "w", encoding="utf-8") as fh:
    json.dump(result, fh, ensure_ascii=False, indent=2)
`

type rangeJobParams struct {
	StartMS      int64
	EndMS        int64
	ReplaceCueID string
}

type jobRunner struct {
	store       store
	dataDir     string
	logger      *appLogger
	queue       chan string
	mu          sync.Mutex
	cancels     map[string]context.CancelFunc
	rangeParams map[string]rangeJobParams
}

func newJobRunner(s store, dataDir string, logger *appLogger) *jobRunner {
	r := &jobRunner{
		store:       s,
		dataDir:     dataDir,
		logger:      logger,
		queue:       make(chan string, 32),
		cancels:     make(map[string]context.CancelFunc),
		rangeParams: make(map[string]rangeJobParams),
	}
	go r.worker()
	return r
}

func (r *jobRunner) enqueueRange(projectID string, startMS, endMS int64, replaceCueID string) (job, error) {
	if endMS <= startMS {
		return job{}, errors.New("框选的时间区间无效")
	}
	if _, _, err := r.store.project(projectID); err != nil {
		return job{}, err
	}
	ts := now()
	item := job{
		ID:        randomID(),
		ProjectID: projectID,
		Kind:      "transcribe_range",
		Status:    "queued",
		Stage:     "queued",
		Message:   "已加入区间识别队列，等待执行",
		Log:       "",
		CreatedAt: ts,
		UpdatedAt: ts,
	}
	if err := r.store.createJob(item); err != nil {
		return job{}, err
	}
	r.mu.Lock()
	r.rangeParams[item.ID] = rangeJobParams{
		StartMS:      startMS,
		EndMS:        endMS,
		ReplaceCueID: strings.TrimSpace(replaceCueID),
	}
	r.mu.Unlock()
	r.logger.Info("job", "区间识别入队 id=%s project=%s range=%d..%d", item.ID[:8], projectID[:8], startMS, endMS)
	r.queue <- item.ID
	return item, nil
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
	r.logger.Info("job", "任务入队 id=%s kind=%s project=%s", item.ID[:8], kind, projectID[:8])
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
		if status == "succeeded" {
			item.Progress = 100
		}
		_ = r.store.updateJob(item)
		if status == "failed" {
			r.logger.Error("job", "[%s/%s] %s", item.Kind, item.ID[:8], message)
		} else if status == "cancelled" {
			r.logger.Warn("job", "[%s/%s] %s", item.Kind, item.ID[:8], message)
		} else {
			r.logger.Info("job", "[%s/%s] (%s %d%%) %s", item.Kind, item.ID[:8], stage, item.Progress, message)
		}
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
	if item.Kind == "transcribe_range" {
		r.mu.Lock()
		params := r.rangeParams[item.ID]
		delete(r.rangeParams, item.ID)
		r.mu.Unlock()
		r.runTranscribeRangeJob(ctx, &item, params, appendLog, setStage, failJob)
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
	item.Progress = 5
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
	item.Progress = 10
	setStage("running", "transcribe", "正在加载模型并识别原文…")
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
		err = runASRCommand(ctx, pyPath, []string{"-c", fasterWhisperPythonScript,
			wavPath, pyModelDir, cfg.ASRLanguage, cfg.ASRDevice, cfg.ASRComputeType, jsonOutPath,
		}, proj.Media.DurationMS, appendLog, func(pct int, posLabel string) {
			if pct > item.Progress {
				item.Progress = pct
				item.Message = fmt.Sprintf("正在识别原文 · %s (%d%%)", posLabel, pct)
				_ = r.store.updateJob(item)
			}
		})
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
			"--vad_filter", "True",
			"--vad_threshold", "0.35",
			"--condition_on_previous_text", "False",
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
		err = runASRCommand(ctx, xxlPath, args, proj.Media.DurationMS, appendLog, func(pct int, posLabel string) {
			if pct > item.Progress {
				item.Progress = pct
				item.Message = fmt.Sprintf("正在识别原文 · %s (%d%%)", posLabel, pct)
				_ = r.store.updateJob(item)
			}
		})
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
	item.Progress = 96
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

var asrEndTimestampRe = regexp.MustCompile(`-->\s*(?:(\d+):)?(\d+):(\d+)\.(\d+)\]`)
var asrSecEndRe = regexp.MustCompile(`-->\s*(\d+(?:\.\d+)?)\]`)

func parseASRProgressMS(line string) (int64, string, bool) {
	if m := asrEndTimestampRe.FindStringSubmatch(line); m != nil {
		h, _ := strconv.Atoi(m[1])
		minVal, _ := strconv.Atoi(m[2])
		secVal, _ := strconv.Atoi(m[3])
		msStr := m[4]
		for len(msStr) < 3 {
			msStr += "0"
		}
		msVal, _ := strconv.Atoi(msStr[:3])
		totalMS := int64(((h*3600+minVal*60+secVal)*1000 + msVal))
		label := fmt.Sprintf("%02d:%02d", h*60+minVal, secVal)
		return totalMS, label, true
	}
	if m := asrSecEndRe.FindStringSubmatch(line); m != nil {
		secFloat, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			totalMS := int64(math.Round(secFloat * 1000))
			totalSec := int(secFloat)
			label := fmt.Sprintf("%02d:%02d", totalSec/60, totalSec%60)
			return totalMS, label, true
		}
	}
	return 0, "", false
}

func runASRCommand(
	ctx context.Context,
	bin string,
	args []string,
	durationMS int64,
	appendLog func(string),
	onProgress func(pct int, posLabel string),
) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return err
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	lastUpdate := time.Time{}
	for scanner.Scan() {
		line := scanner.Text()
		appendLog(line)
		if durationMS > 0 {
			if posMS, label, ok := parseASRProgressMS(line); ok {
				pct := 10 + int(min(85, max(0, posMS*85/durationMS)))
				if time.Since(lastUpdate) >= 350*time.Millisecond {
					lastUpdate = time.Now()
					onProgress(pct, label)
				}
			}
		}
	}
	return cmd.Wait()
}

func (r *jobRunner) runTranscribeRangeJob(
	ctx context.Context,
	item *job,
	params rangeJobParams,
	appendLog func(string),
	setStage func(string, string, string),
	failJob func(error),
) {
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
	if strings.TrimSpace(cfg.ASRModelDir) == "" {
		failJob(errors.New("尚未配置本地 Whisper 模型目录，请在设置页选择模型目录"))
		return
	}

	clipStart := max(int64(0), params.StartMS-150)
	clipEnd := params.EndMS + 150
	if proj.Media.DurationMS > 0 && clipEnd > proj.Media.DurationMS {
		clipEnd = proj.Media.DurationMS
	}
	clipDur := max(int64(100), clipEnd-clipStart)

	workDir := filepath.Join(r.dataDir, "projects", proj.ID, "previews", "range_"+item.ID[:8])
	if err := os.MkdirAll(workDir, 0700); err != nil {
		failJob(fmt.Errorf("创建临时目录失败：%w", err))
		return
	}
	defer os.RemoveAll(workDir)

	item.Progress = 8
	setStage("running", "extract_audio", "正在切取所选区间音频…")
	ffmpegPath, err := toolPath("ffmpeg", cfg.FFmpeg)
	if err != nil {
		failJob(errors.New("找不到 FFmpeg，请在设置页配置 FFmpeg 路径"))
		return
	}
	wavPath := filepath.Join(workDir, "range_16k.wav")
	startSec := fmt.Sprintf("%.3f", float64(clipStart)/1000.0)
	durSec := fmt.Sprintf("%.3f", float64(clipDur)/1000.0)
	out, err := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", startSec, "-t", durSec, "-i", mediaPath,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wavPath,
	).CombinedOutput()
	appendLog(string(out))
	if err != nil {
		failJob(fmt.Errorf("切取区间音频失败：%w", err))
		return
	}

	item.Progress = 15
	setStage("running", "transcribe", "正在识别所选区间（已关闭 VAD 过滤并自动分段）…")
	jsonOutPath := filepath.Join(workDir, "range_output.json")
	if cfg.ASREngine == "faster-whisper-python" {
		pyPath, err := toolPath("python", cfg.ASRPython)
		if err != nil {
			failJob(errors.New("找不到 Python 解释器，请在设置页配置路径"))
			return
		}
		pyModelDir, err := resolveDirectModelDir(cfg.ASRModelDir)
		if err != nil {
			failJob(err)
			return
		}
		pyRangeScript := `import json, sys
from faster_whisper import WhisperModel
wav_path, model_dir, language, device, compute_type, out_path = sys.argv[1:7]
model = WhisperModel(model_dir, device=device, compute_type=compute_type)
lang_arg = None if language in ("", "auto") else language
segments, info = model.transcribe(wav_path, language=lang_arg, beam_size=5, vad_filter=False, condition_on_previous_text=False)
result = {
    "language": getattr(info, "language", language),
    "segments": [
        {"start": float(seg.start), "end": float(seg.end), "text": (seg.text or "").strip()}
        for seg in (lambda it: [print(f"[{seg.start:.3f} --> {seg.end:.3f}]", flush=True) or seg for seg in it])(segments)
        if (seg.text or "").strip()
    ],
}
with open(out_path, "w", encoding="utf-8") as fh:
    json.dump(result, fh, ensure_ascii=False, indent=2)
`
		err = runASRCommand(ctx, pyPath, []string{"-c", pyRangeScript,
			wavPath, pyModelDir, cfg.ASRLanguage, cfg.ASRDevice, cfg.ASRComputeType, jsonOutPath,
		}, clipDur, appendLog, func(pct int, posLabel string) {
			if pct > item.Progress {
				item.Progress = pct
				item.Message = fmt.Sprintf("正在识别所选区间 · %s (%d%%)", posLabel, pct)
				_ = r.store.updateJob(*item)
			}
		})
		if err != nil {
			failJob(fmt.Errorf("区间识别失败：%w", err))
			return
		}
	} else {
		xxlPath, err := toolPath("faster-whisper-xxl", cfg.ASRXXLPath)
		if err != nil {
			failJob(errors.New("找不到 Faster-Whisper-XXL，请在设置页配置路径"))
			return
		}
		modelDir, modelName, err := resolveXXLModelArgs(cfg.ASRModelDir)
		if err != nil {
			failJob(err)
			return
		}
		args := []string{
			wavPath,
			"--model", modelName,
			"--model_dir", modelDir,
			"--output_format", "json",
			"--output_dir", workDir,
			"--device", cfg.ASRDevice,
			"--compute_type", cfg.ASRComputeType,
			"--vad_filter", "False",
			"--condition_on_previous_text", "False",
		}
		if cfg.ASRLanguage != "" && cfg.ASRLanguage != "auto" {
			args = append(args, "--language", cfg.ASRLanguage)
		}
		jsonOutPath = filepath.Join(workDir, "range_16k.json")
		_ = os.Remove(jsonOutPath)
		err = runASRCommand(ctx, xxlPath, args, clipDur, appendLog, func(pct int, posLabel string) {
			if pct > item.Progress {
				item.Progress = pct
				item.Message = fmt.Sprintf("正在识别所选区间 · %s (%d%%)", posLabel, pct)
				_ = r.store.updateJob(*item)
			}
		})
		if err != nil {
			if info, statErr := os.Stat(jsonOutPath); statErr == nil && info.Size() > 0 && ctx.Err() == nil {
				appendLog(fmt.Sprintf("提示：Faster-Whisper-XXL 退出阶段返回异常状态 (%v)，但已检测到有效识别结果文件，继续导入。", err))
			} else {
				failJob(fmt.Errorf("区间识别失败：%w", err))
				return
			}
		}
	}

	item.Progress = 90
	setStage("validating", "apply_cues", "正在解析分段并合并字幕…")
	rawJSON, err := os.ReadFile(jsonOutPath)
	var generated []cue
	if err == nil {
		generated, _ = parseASRSegments(rawJSON, clipDur)
	}

	// Pass 2 fallback: if heavy BGM buried the vocal, retry once with FFmpeg vocal-bandpass + dynamic normalization
	if len(generated) == 0 && ctx.Err() == nil {
		item.Progress = 92
		setStage("running", "transcribe", "首次未检出人声，正在尝试人声频段增强重识别…")
		boostWav := filepath.Join(workDir, "range_vocal.wav")
		boostOut, boostErr := exec.CommandContext(ctx, ffmpegPath,
			"-y", "-hide_banner", "-loglevel", "error",
			"-i", wavPath,
			"-af", "highpass=f=180,lowpass=f=3800,dynaudnorm=f=150:g=15",
			"-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", boostWav,
		).CombinedOutput()
		appendLog(string(boostOut))
		if boostErr == nil {
			var boostJSON string
			if cfg.ASREngine == "faster-whisper-python" {
				if pyPath, pErr := toolPath("python", cfg.ASRPython); pErr == nil {
					if pyModelDir, mErr := resolveDirectModelDir(cfg.ASRModelDir); mErr == nil {
						boostJSON = filepath.Join(workDir, "range_vocal_out.json")
						pyBoostScript := `import json, sys
from faster_whisper import WhisperModel
wav_path, model_dir, language, device, compute_type, out_path = sys.argv[1:7]
model = WhisperModel(model_dir, device=device, compute_type=compute_type)
lang_arg = None if language in ("", "auto") else language
segments, _ = model.transcribe(wav_path, language=lang_arg, beam_size=5, vad_filter=False, condition_on_previous_text=False, no_speech_threshold=0.9)
with open(out_path, "w", encoding="utf-8") as fh:
    json.dump({"segments": [{"start": float(s.start), "end": float(s.end), "text": (s.text or "").strip()} for s in segments if (s.text or "").strip()]}, fh, ensure_ascii=False)
`
						_ = exec.CommandContext(ctx, pyPath, "-c", pyBoostScript,
							boostWav, pyModelDir, cfg.ASRLanguage, cfg.ASRDevice, cfg.ASRComputeType, boostJSON,
						).Run()
					}
				}
			} else if xxlPath, xErr := toolPath("faster-whisper-xxl", cfg.ASRXXLPath); xErr == nil {
				if modelDir, modelName, mErr := resolveXXLModelArgs(cfg.ASRModelDir); mErr == nil {
					boostArgs := []string{
						boostWav, "--model", modelName, "--model_dir", modelDir,
						"--output_format", "json", "--output_dir", workDir,
						"--device", cfg.ASRDevice, "--compute_type", cfg.ASRComputeType,
						"--vad_filter", "False", "--condition_on_previous_text", "False",
					}
					if cfg.ASRLanguage != "" && cfg.ASRLanguage != "auto" {
						boostArgs = append(boostArgs, "--language", cfg.ASRLanguage)
					}
					boostJSON = filepath.Join(workDir, "range_vocal.json")
					_ = os.Remove(boostJSON)
					_ = exec.CommandContext(ctx, xxlPath, boostArgs...).Run()
				}
			}
			if boostJSON != "" {
				if rawBoost, rErr := os.ReadFile(boostJSON); rErr == nil {
					generated, _ = parseASRSegments(rawBoost, clipDur)
				}
			}
		}
	}

	fallbackBlank := false
	if len(generated) == 0 {
		// Preserve user's exact framed interval as a blank cue so they can type/paste lyrics directly
		fallbackBlank = true
		sMS := max(int64(0), params.StartMS)
		eMS := max(sMS+100, params.EndMS)
		if proj.Media.DurationMS > 0 && eMS > proj.Media.DurationMS {
			eMS = proj.Media.DurationMS
		}
		generated = []cue{{
			ID:           randomID(),
			SpeechStart:  sMS,
			SpeechEnd:    eMS,
			DisplayStart: sMS,
			DisplayEnd:   eMS,
			Source:       "",
			Target:       "",
			Locked:       false,
			Review:       review{Source: "pending", Translation: "pending", Speaker: "pending"},
		}}
	} else {
		for i := range generated {
			generated[i].SpeechStart = min(proj.Media.DurationMS, clipStart+generated[i].SpeechStart)
			generated[i].SpeechEnd = min(proj.Media.DurationMS, max(generated[i].SpeechStart+100, clipStart+generated[i].SpeechEnd))
			generated[i].DisplayStart = generated[i].SpeechStart
			generated[i].DisplayEnd = generated[i].SpeechEnd
		}
	}

	latestProj, _, err := r.store.project(proj.ID)
	if err != nil {
		failJob(fmt.Errorf("刷新项目失败：%w", err))
		return
	}
	kept := make([]cue, 0, len(latestProj.Cues)+len(generated))
	for _, existing := range latestProj.Cues {
		if params.ReplaceCueID != "" && existing.ID == params.ReplaceCueID {
			continue
		}
		kept = append(kept, existing)
	}
	kept = append(kept, generated...)
	slices.SortFunc(kept, func(a, b cue) int {
		if c := cmp.Compare(a.DisplayStart, b.DisplayStart); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	latestProj.Cues = kept
	latestProj.Speakers = mergeDiscoveredSpeakers(latestProj.Speakers, generated)
	latestProj.Revision++
	updated, err := r.store.update(latestProj)
	if err != nil || !updated {
		failJob(errors.New("写入区间识别结果时项目发生并发更新，请保存后重试"))
		return
	}
	if fallbackBlank {
		setStage("succeeded", "succeeded", "背景音较强未能识别出人声，已为你保留该区间空白字幕（标记为「新识别」），可直接输入原文")
	} else {
		action := "新增"
		if params.ReplaceCueID != "" {
			action = "重识别并生成"
		}
		setStage("succeeded", "succeeded", fmt.Sprintf("区间识别完成，已%s %d 条待复核字幕（已标为「新识别」）", action, len(generated)))
	}
}
