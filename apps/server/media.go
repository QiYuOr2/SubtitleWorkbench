package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func toolPath(name, configured string) (string, error) {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("%s 必须填写可执行文件的绝对路径", name)
		}
		return exec.LookPath(configured)
	}
	return exec.LookPath(name)
}

type toolStatus struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Version string `json:"version"`
	Error   string `json:"error"`
}

func checkTool(ctx context.Context, name, configured string) toolStatus {
	report := toolStatus{Name: name}
	path, err := toolPath(name, configured)
	if err == nil {
		report.Path = path
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var data []byte
		data, err = exec.CommandContext(ctx, path, "-version").Output()
		if err == nil {
			first, _, _ := strings.Cut(string(data), "\n")
			if strings.HasPrefix(first, name+" version ") {
				report.Version = strings.TrimSpace(first)
				return report
			}
			err = errors.New("无法识别工具版本")
		}
	}
	report.Error = err.Error()
	return report
}

func checkASREngine(ctx context.Context, cfg settings) toolStatus {
	normalizeSettings(&cfg)
	if cfg.ASREngine == "faster-whisper-python" {
		report := toolStatus{Name: "faster-whisper (Python)"}
		path, err := toolPath("python", cfg.ASRPython)
		if err != nil {
			report.Error = "未找到 Python 解释器，请在上方选择路径"
			return report
		}
		report.Path = path
		ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, path, "-c", "import faster_whisper; print(getattr(faster_whisper, '__version__', 'installed'))").CombinedOutput()
		if err != nil {
			report.Error = "该 Python 环境未安装 faster-whisper：" + strings.TrimSpace(string(out))
			return report
		}
		report.Version = "faster-whisper " + strings.TrimSpace(string(out))
		return report
	}

	report := toolStatus{Name: "Faster-Whisper-XXL"}
	path, err := toolPath("faster-whisper-xxl", cfg.ASRXXLPath)
	if err != nil {
		report.Error = "未找到 Faster-Whisper-XXL 可执行程序，请在上方选择路径"
		return report
	}
	report.Path = path
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		// Some XXL builds print version or usage with non-zero exit on --version; fallback to file stat check
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() {
			report.Version = "可执行文件就绪"
			return report
		}
		report.Error = err.Error()
		return report
	}
	first, _, _ := strings.Cut(string(out), "\n")
	if strings.TrimSpace(first) == "" {
		report.Version = "可执行文件就绪"
	} else {
		report.Version = strings.TrimSpace(first)
	}
	return report
}

func checkModelDir(configured string) toolStatus {
	report := toolStatus{Name: "Whisper 模型目录", Path: configured}
	if strings.TrimSpace(configured) == "" {
		report.Error = "尚未配置模型目录（自动生成字幕需要）"
		return report
	}
	info, err := os.Stat(configured)
	if err != nil || !info.IsDir() {
		report.Error = "模型目录不存在或无法访问"
		return report
	}
	entries, err := os.ReadDir(configured)
	if err != nil || len(entries) == 0 {
		report.Error = "模型目录为空"
		return report
	}
	if hasModelFiles(configured) {
		report.Version = fmt.Sprintf("模型目录就绪（%s）", filepath.Base(configured))
		return report
	}
	found := []string{}
	for _, entry := range entries {
		if entry.IsDir() && hasModelFiles(filepath.Join(configured, entry.Name())) {
			found = append(found, entry.Name())
		}
	}
	if len(found) > 0 {
		report.Version = fmt.Sprintf("检测到 %d 个可用模型：%s", len(found), strings.Join(found, ", "))
		return report
	}
	report.Error = "所选目录及其一级子目录中未检测到 model.bin，请确认选择了正确的 Whisper 模型目录"
	return report
}

func probe(ctx context.Context, ffprobe, path string) (media, error) {
	if !filepath.IsAbs(path) {
		return media{}, errors.New("请输入媒体文件的绝对路径")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return media{}, errors.New("找不到可读取的媒体文件")
	}
	program, err := toolPath("ffprobe", ffprobe)
	if err != nil {
		return media{}, errors.New("找不到 ffprobe，请在设置中配置")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, program, "-v", "error", "-protocol_whitelist", "file",
		"-show_entries", "format=duration:stream=codec_type,codec_name,width,height:stream_disposition=attached_pic", "-of", "json", "-i", path).Output()
	if err != nil {
		return media{}, fmt.Errorf("ffprobe 无法读取这个文件：%w", err)
	}
	var result struct {
		Format  struct{ Duration string }
		Streams []struct {
			Kind        string `json:"codec_type"`
			Codec       string `json:"codec_name"`
			Width       int
			Height      int
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			}
		}
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return media{}, errors.New("无法解析 ffprobe 的输出")
	}
	duration, err := strconv.ParseFloat(result.Format.Duration, 64)
	if err != nil || !(duration > 0 && duration < 360000) {
		return media{}, errors.New("无法读取有效的媒体时长")
	}
	item := media{Name: info.Name(), DurationMS: max(1, int64(duration*1000+0.5))}
	for _, stream := range result.Streams {
		if stream.Kind == "video" && stream.Disposition.AttachedPic == 0 && item.VideoCodec == "" {
			item.Width, item.Height, item.VideoCodec = stream.Width, stream.Height, stream.Codec
		}
		if stream.Kind == "audio" && item.AudioCodec == "" {
			item.AudioCodec = stream.Codec
		}
	}
	if item.VideoCodec == "" && item.AudioCodec == "" {
		return media{}, errors.New("文件中没有可用的音视频轨道")
	}
	return item, nil
}

func computeWaveform(ctx context.Context, ffmpeg, path string, buckets int) ([]float64, error) {
	if buckets <= 0 {
		buckets = 360
	}
	program, err := toolPath("ffmpeg", ffmpeg)
	if err != nil {
		return nil, errors.New("找不到 FFmpeg，无法提取波形")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, program,
		"-v", "error", "-i", path, "-vn", "-ac", "1", "-ar", "4000", "-f", "s16le", "-",
	).Output()
	if err != nil {
		return nil, fmt.Errorf("提取音频波形失败：%w", err)
	}
	totalSamples := len(data) / 2
	if totalSamples == 0 {
		return make([]float64, buckets), nil
	}
	peaks := make([]float64, buckets)
	maxPeak := 0.0
	for i := 0; i < buckets; i++ {
		start := i * totalSamples / buckets
		end := (i + 1) * totalSamples / buckets
		if end <= start {
			end = min(totalSamples, start+1)
		}
		peak := 0.0
		for j := start; j < end; j++ {
			sample := int16(binary.LittleEndian.Uint16(data[j*2 : j*2+2]))
			amp := math.Abs(float64(sample)) / 32768.0
			if amp > peak {
				peak = amp
			}
		}
		peaks[i] = peak
		if peak > maxPeak {
			maxPeak = peak
		}
	}
	if maxPeak > 0 {
		for i := range peaks {
			peaks[i] = math.Round((peaks[i]/maxPeak)*1000) / 1000
		}
	}
	return peaks, nil
}
