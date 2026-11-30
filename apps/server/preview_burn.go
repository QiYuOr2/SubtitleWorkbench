package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func renderPreviewFrame(ctx context.Context, ffmpeg, dataDir, mediaPath string, item project, timeMS int64) ([]byte, error) {
	program, err := toolPath("ffmpeg", ffmpeg)
	if err != nil {
		return nil, errors.New("找不到 FFmpeg，请在设置页配置 FFmpeg 路径")
	}
	previewDir := filepath.Join(dataDir, "projects", item.ID, "previews")
	if err := os.MkdirAll(previewDir, 0700); err != nil {
		return nil, fmt.Errorf("创建预览目录失败：%w", err)
	}
	assFile := fmt.Sprintf("preview_%s.ass", randomID()[:8])
	assPath := filepath.Join(previewDir, assFile)
	if err := os.WriteFile(assPath, []byte(compileASS(item)), 0600); err != nil {
		return nil, fmt.Errorf("写入临时 ASS 失败：%w", err)
	}
	defer os.Remove(assPath)

	sec := fmt.Sprintf("%.3f", float64(max(0, timeMS))/1000.0)
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	// Run with cmd.Dir = previewDir so the subtitles filter uses a simple filename (no Windows drive-letter escaping bugs)
	// Use -copyts so input-side -ss preserves original subtitle timestamps (Tech Spec §8.3)
	cmd := exec.CommandContext(ctx, program,
		"-v", "error",
		"-ss", sec,
		"-copyts",
		"-i", mediaPath,
		"-vf", "subtitles="+assFile,
		"-frames:v", "1",
		"-f", "image2pipe",
		"-vcodec", "png",
		"-",
	)
	cmd.Dir = previewDir
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && len(exitErr.Stderr) > 0 {
			return nil, fmt.Errorf("FFmpeg 渲染验收帧失败：%s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("FFmpeg 渲染验收帧失败：%w", err)
	}
	if len(out) == 0 {
		return nil, errors.New("FFmpeg 未输出图像帧（请确认该时间点在视频时长范围内）")
	}
	return out, nil
}

func nextRevisionOutputPaths(dir, baseName string) (videoPath, assPath string) {
	clean := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(baseName))
	clean = strings.Trim(clean, " .")
	if clean == "" {
		clean = "subtitle"
	}
	stamp := time.Now().Format("060102-150405")
	for idx := 1; idx < 100; idx++ {
		suffix := "_" + stamp
		if idx > 1 {
			suffix = fmt.Sprintf("_%s_%02d", stamp, idx)
		}
		v := filepath.Join(dir, clean+suffix+".mp4")
		a := filepath.Join(dir, clean+suffix+".ass")
		_, errV := os.Stat(v)
		_, errA := os.Stat(a)
		if errors.Is(errV, os.ErrNotExist) && errors.Is(errA, os.ErrNotExist) {
			return v, a
		}
	}
	id := randomID()[:6]
	return filepath.Join(dir, clean+"_"+stamp+"_"+id+".mp4"), filepath.Join(dir, clean+"_"+stamp+"_"+id+".ass")
}

func (r *jobRunner) runBurnJob(ctx context.Context, item *job, appendLog func(string), setStage func(string, string, string), failJob func(error)) {
	cfg, err := r.store.settings()
	if err != nil {
		failJob(fmt.Errorf("读取配置失败：%w", err))
		return
	}
	ffmpegPath, err := toolPath("ffmpeg", cfg.FFmpeg)
	if err != nil {
		failJob(errors.New("找不到 FFmpeg，请在设置页配置 FFmpeg 路径"))
		return
	}
	proj, mediaPath, err := r.store.project(item.ProjectID)
	if err != nil {
		failJob(fmt.Errorf("读取项目失败：%w", err))
		return
	}
	if proj.Media.VideoCodec == "" {
		failJob(errors.New("当前项目没有视频轨，无法压制视频"))
		return
	}
	if len(proj.Cues) == 0 {
		failJob(errors.New("当前项目没有字幕，请先添加或识别字幕"))
		return
	}

	outDir := strings.TrimSpace(cfg.ExportDir)
	if outDir == "" {
		outDir = filepath.Join(r.dataDir, "projects", proj.ID, "exports")
	}
	if err := os.MkdirAll(outDir, 0700); err != nil {
		failJob(fmt.Errorf("创建输出目录失败：%w", err))
		return
	}

	finalVideo, finalASS := nextRevisionOutputPaths(outDir, proj.Name)
	workDir := filepath.Join(r.dataDir, "projects", proj.ID, "exports")
	if err := os.MkdirAll(workDir, 0700); err != nil {
		failJob(fmt.Errorf("创建导出临时目录失败：%w", err))
		return
	}
	tempASSName := fmt.Sprintf("burn_%s.ass", randomID()[:8])
	tempASSPath := filepath.Join(workDir, tempASSName)
	assContent := compileASS(proj)
	if err := os.WriteFile(tempASSPath, []byte(assContent), 0600); err != nil {
		failJob(fmt.Errorf("写入临时 ASS 失败：%w", err))
		return
	}
	defer os.Remove(tempASSPath)

	partialVideo := finalVideo + ".partial.mp4"
	defer os.Remove(partialVideo)

	setStage("running", "burn_video", fmt.Sprintf("正在压制 %s（写入临时文件，不覆盖原视频）…", filepath.Base(finalVideo)))
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", mediaPath,
		"-vf", "subtitles="+tempASSName,
		"-c:v", "libx264",
		"-preset", "medium",
		"-crf", "18",
		"-pix_fmt", "yuv420p",
		"-c:a", "copy",
		"-movflags", "+faststart",
		partialVideo,
	)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	appendLog(string(out))
	if err != nil {
		failJob(fmt.Errorf("FFmpeg 压制失败：%w", err))
		return
	}

	setStage("validating", "validate_video", "正在用 ffprobe 校验压制成品…")
	if _, err := probe(ctx, cfg.FFprobe, partialVideo); err != nil {
		failJob(fmt.Errorf("压制文件校验未通过（已清理临时文件）：%w", err))
		return
	}

	if err := os.WriteFile(finalASS, []byte(assContent), 0644); err != nil {
		failJob(fmt.Errorf("写入同修订 ASS 失败：%w", err))
		return
	}
	if err := os.Rename(partialVideo, finalVideo); err != nil {
		failJob(fmt.Errorf("发布成品视频失败：%w", err))
		return
	}
	appendLog("输出视频：" + finalVideo + "\n配套 ASS：" + finalASS)
	setStage("succeeded", "succeeded", fmt.Sprintf("压制并校验完成：%s", finalVideo))
}

func proxyVideoPath(dataDir, projectID string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "projects", projectID, "previews", "proxy.mp4")
}

func (r *jobRunner) runProxyJob(ctx context.Context, item *job, appendLog func(string), setStage func(string, string, string), failJob func(error)) {
	cfg, err := r.store.settings()
	if err != nil {
		failJob(fmt.Errorf("读取配置失败：%w", err))
		return
	}
	ffmpegPath, err := toolPath("ffmpeg", cfg.FFmpeg)
	if err != nil {
		failJob(errors.New("找不到 FFmpeg，请在设置页配置 FFmpeg 路径"))
		return
	}
	proj, mediaPath, err := r.store.project(item.ProjectID)
	if err != nil {
		failJob(fmt.Errorf("读取项目失败：%w", err))
		return
	}
	if proj.Media.VideoCodec == "" {
		failJob(errors.New("当前项目没有视频轨，无需生成审片代理"))
		return
	}
	outPath := proxyVideoPath(r.dataDir, proj.ID)
	if err := os.MkdirAll(filepath.Dir(outPath), 0700); err != nil {
		failJob(fmt.Errorf("创建代理目录失败：%w", err))
		return
	}
	partial := outPath + ".partial.mp4"
	defer os.Remove(partial)

	setStage("running", "proxy", "正在生成 H.264/AAC 浏览器审片代理（导出与压制仍使用原视频）…")
	out, err := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-i", mediaPath,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		partial,
	).CombinedOutput()
	appendLog(string(out))
	if err != nil {
		failJob(fmt.Errorf("生成审片代理失败：%w", err))
		return
	}
	if err := os.Rename(partial, outPath); err != nil {
		failJob(fmt.Errorf("保存代理视频失败：%w", err))
		return
	}
	setStage("succeeded", "succeeded", "H.264 审片代理已生成，刷新播放器即可流畅预览")
}

func retranscribeCueClip(ctx context.Context, cfg settings, dataDir, projectID, mediaPath string, startMS, endMS int64) (string, error) {
	ffmpegPath, err := toolPath("ffmpeg", cfg.FFmpeg)
	if err != nil {
		return "", errors.New("找不到 FFmpeg，请在设置页配置")
	}
	if strings.TrimSpace(cfg.ASRModelDir) == "" {
		return "", errors.New("尚未配置本地 Whisper 模型目录，请在设置页配置")
	}
	clipStart := max(int64(0), startMS-250)
	clipEnd := endMS + 250
	if clipEnd <= clipStart {
		return "", errors.New("该句时间区间无效")
	}
	workDir := filepath.Join(dataDir, "projects", projectID, "previews", "clip_"+randomID()[:8])
	if err := os.MkdirAll(workDir, 0700); err != nil {
		return "", err
	}
	defer os.RemoveAll(workDir)

	wavPath := filepath.Join(workDir, "clip.wav")
	startSec := fmt.Sprintf("%.3f", float64(clipStart)/1000.0)
	durSec := fmt.Sprintf("%.3f", float64(clipEnd-clipStart)/1000.0)
	if out, err := exec.CommandContext(ctx, ffmpegPath,
		"-y", "-hide_banner", "-loglevel", "error",
		"-ss", startSec, "-t", durSec, "-i", mediaPath,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", wavPath,
	).CombinedOutput(); err != nil {
		return "", fmt.Errorf("切取局部音频失败：%s", strings.TrimSpace(string(out)))
	}

	var jsonOutPath string
	if cfg.ASREngine == "faster-whisper-python" {
		pyPath, err := toolPath("python", cfg.ASRPython)
		if err != nil {
			return "", errors.New("找不到 Python 解释器，请在设置页配置")
		}
		pyModelDir, err := resolveDirectModelDir(cfg.ASRModelDir)
		if err != nil {
			return "", err
		}
		jsonOutPath = filepath.Join(workDir, "clip.json")
		pyClipScript := `import json, sys\nfrom faster_whisper import WhisperModel\nwav_path, model_dir, language, device, compute_type, out_path = sys.argv[1:7]\nmodel = WhisperModel(model_dir, device=device, compute_type=compute_type)\nlang_arg = None if language in ("", "auto") else language\nsegments, _ = model.transcribe(wav_path, language=lang_arg, beam_size=5, vad_filter=False, condition_on_previous_text=False)\nwith open(out_path, "w", encoding="utf-8") as fh:\n    json.dump({"segments": [{"start": float(s.start), "end": float(s.end), "text": (s.text or "").strip()} for s in segments if (s.text or "").strip()]}, fh, ensure_ascii=False)\n`
		if out, err := exec.CommandContext(ctx, pyPath, "-c", pyClipScript,
			wavPath, pyModelDir, cfg.ASRLanguage, cfg.ASRDevice, cfg.ASRComputeType, jsonOutPath,
		).CombinedOutput(); err != nil {
			return "", fmt.Errorf("局部重识别失败：%s", strings.TrimSpace(string(out)))
		}
	} else {
		xxlPath, err := toolPath("faster-whisper-xxl", cfg.ASRXXLPath)
		if err != nil {
			return "", errors.New("找不到 Faster-Whisper-XXL，请在设置页配置")
		}
		modelDir, modelName, err := resolveXXLModelArgs(cfg.ASRModelDir)
		if err != nil {
			return "", err
		}
		args := []string{
			wavPath, "--model", modelName, "--model_dir", modelDir,
			"--output_format", "json", "--output_dir", workDir,
			"--device", cfg.ASRDevice, "--compute_type", cfg.ASRComputeType,
			"--vad_filter", "False", "--condition_on_previous_text", "False",
		}
		if cfg.ASRLanguage != "" && cfg.ASRLanguage != "auto" {
			args = append(args, "--language", cfg.ASRLanguage)
		}
		jsonOutPath = filepath.Join(workDir, "clip.json")
		_ = os.Remove(jsonOutPath)
		if out, err := exec.CommandContext(ctx, xxlPath, args...).CombinedOutput(); err != nil {
			if info, statErr := os.Stat(jsonOutPath); statErr != nil || info.Size() == 0 || ctx.Err() != nil {
				return "", fmt.Errorf("局部重识别失败：%s", strings.TrimSpace(string(out)))
			}
		}
	}

	raw, err := os.ReadFile(jsonOutPath)
	if err != nil {
		return "", errors.New("未能读取局部重识别结果")
	}
	cues, err := parseASRSegments(raw, 0)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(cues))
	for _, c := range cues {
		if t := strings.TrimSpace(c.Source); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, " "), nil
}
