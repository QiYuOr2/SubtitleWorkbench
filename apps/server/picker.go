package main

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func pickSystemPath(ctx context.Context, kind, preset string) (string, error) {
	if runtime.GOOS != "windows" {
		return "", errors.New("系统文件选择框仅支持 Windows，请直接粘贴绝对路径")
	}
	var script string
	switch kind {
	case "folder":
		script = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.ShowNewFolderButton = $true
if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Write($d.SelectedPath) }`
	case "file":
		filter := "All Files (*.*)|*.*"
		switch preset {
		case "media":
			filter = "Media Files (*.mp4;*.mkv;*.mov;*.webm;*.mp3;*.wav;*.m4a;*.flac)|*.mp4;*.mkv;*.mov;*.webm;*.mp3;*.wav;*.m4a;*.flac|All Files (*.*)|*.*"
		case "exe":
			filter = "Executable Files (*.exe)|*.exe|All Files (*.*)|*.*"
		}
		script = `[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Filter = '` + filter + `'
if ($d.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { [Console]::Write($d.FileName) }`
	default:
		return "", errors.New("不支持的选择类型")
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-STA", "-Command", script).Output()
	if err != nil {
		return "", errors.New("无法打开系统文件选择框，请直接粘贴绝对路径")
	}
	return strings.TrimSpace(string(out)), nil
}
