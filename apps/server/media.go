package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
