# 本地双语字幕工作台

[![License: MIT](https://img.shields.io/badge/License-MIT-4c50a1.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](https://go.dev/)
[![Vue](https://img.shields.io/badge/Vue-3.5-42B883.svg)](https://vuejs.org/)
[![UnoCSS](https://img.shields.io/badge/UnoCSS-presetWind4-333333.svg)](https://unocss.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows-0078D6.svg)](#快速开始)

运行在 Windows 本地的日→中双语字幕校对、排版与压制工具。Go 单文件后端内嵌 Vue 3 前端与 SQLite，本地离线优先。

![界面预览](docs/assets/preview.jpg)

## 核心特性

- **可缩放时间轴与高精度波形**：支持 `1×–12×` 缩放（`Ctrl + 滚轮`）、动态时间刻度尺与 4000 点多级细化波形；字幕块支持拖拽平移、边缘缩放、拆句、合并、整轨平移、三种接续模式及右键菜单（本段重识别 / 删除）。
- **审片预览与 FFmpeg 验收帧**：支持空格键播放/暂停、循环当前句、倍速播放、自定义上下句快捷键、H.264 审片代理，以及实时 `libass` 验收帧对比。
- **本地离线识别与框选补录**：支持 [Faster-Whisper-XXL](https://github.com/Purfview/whisper-standalone-win/releases) 与本地 `faster-whisper`，支持说话人分离、时间轴框选区间自动分段识别（含人声增强重试与空白字幕兜底）及「新识别」高亮定位。
- **上下文自动翻译**：兼容任意 OpenAI `/chat/completions` 接口与术语表，采用不可变前缀 + 追加式多轮对话兼顾语境连贯与缓存命中。
- **三级级联样式与底框**：支持「全部字幕 → 按角色 → 当前字幕」覆盖、满宽/紧贴文字半透明底框，导出与压制均以短时间戳落盘，绝不覆盖原视频。

## 快速开始

### 环境要求
- 运行：Windows 10 / 11 + [FFmpeg](https://ffmpeg.org/download.html)（含 `ffprobe`）
- 构建：[Go 1.24.4+](https://go.dev/dl/)、Node.js（`^22.18.0 || ^24.11.0 || >=26.0.0`）、`pnpm`、`vite-plus`（`vp`）

### 构建与运行

```powershell
# 安装依赖
pnpm install --frozen-lockfile

# 开发模式（http://127.0.0.1:5173）
vp run dev

# 打包 Windows 独立发布版（输出至 dist/SubtitleWorkbench/）
vp run release:windows
```

双击根目录或发布目录中的 `Start-SubtitleWorkbench.cmd` 即可启动（默认 `http://127.0.0.1:8765`，数据存于 `%LOCALAPPDATA%\SubtitleWorkbench\`）。便携运行可使用：

```powershell
.\SubtitleWorkbench.exe -open -data .\data
```

## 可选工具配置

在右上角「设置」中按需配置：

| 功能 | 工具 / 服务 | 官方地址 |
| --- | --- | --- |
| 媒体探测、波形、验收帧与压制 | FFmpeg / ffprobe | [FFmpeg 官方下载](https://ffmpeg.org/download.html) |
| 本地语音识别 | Faster-Whisper-XXL | [GitHub Releases](https://github.com/Purfview/whisper-standalone-win/releases) |
| Whisper 模型 | CTranslate2 本地模型目录 | [Systran faster-whisper](https://huggingface.co/collections/Systran/faster-whisper)（[large-v2](https://huggingface.co/Systran/faster-whisper-large-v2) / [large-v3](https://huggingface.co/Systran/faster-whisper-large-v3)） |
| 自动翻译 | 本地 Ollama / vLLM 或远程 OpenAI API | 在「设置 → 自动翻译」填写接口与术语表 |

## 安全与隐私

- 仅监听 `127.0.0.1`，不对外网暴露端口。
- 翻译 API Key 仅存本机 SQLite，前端不回显明文、不写入日志。
- 源媒体只读引用，压制与导出均生成新文件，不覆盖原视频。

## 目录结构

- `apps/server/`：Go API、SQLite、FFmpeg、ASR、翻译与 ASS 编译
- `apps/web/`：Vue 3 + TypeScript + UnoCSS 前端
- `scripts/`：Windows 构建与启动脚本
- `docs/`：技术方案与预览图

## 开源协议

[MIT License](LICENSE)
