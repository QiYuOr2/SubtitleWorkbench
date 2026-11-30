# SubtitleWorkbench · 本地双语字幕工作台

[![License: MIT](https://img.shields.io/badge/License-MIT-4c50a1.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](https://go.dev/)
[![Vue](https://img.shields.io/badge/Vue-3.5-42B883.svg)](https://vuejs.org/)
[![UnoCSS](https://img.shields.io/badge/UnoCSS-presetWind4-333333.svg)](https://unocss.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows-0078D6.svg)](#windows-独立运行)

面向 Windows 的本地化日→中双语字幕校对、排版与压制工作台。单文件 Go 后端内嵌 Vue 3 前端与零 CGO SQLite 数据库，开箱即用，支持本地 Whisper 语音识别、上下文前缀缓存自动翻译、双轨时间轴精调、三级级联字幕样式及 FFmpeg 验收帧与非覆盖视频压制。

![SubtitleWorkbench 界面预览](docs/assets/preview.jpg)

## 核心特性

### 媒体预览与双轨时间轴
- **真实音频波形 + 双轨时间轴**：通过 FFmpeg 提取音频峰值生成波形轨；**语音区间**保持只读基准，**字幕区间**支持直接拖拽平移、左右边缘缩放、播放点拆句、与下句合并、整轨毫秒平移及三种接续模式（原始区间 / 短间隔接续 / 全部连续）。
- **视频审片与验收帧**：支持 60fps 播放头同步、循环当前句、倍速播放、画面内上下拖拽底部锚点；一键切换 **FFmpeg `libass` 验收帧**实时核对最终渲染效果；浏览器无法解码的封装可生成 H.264 审片代理（压制仍使用原视频）。

### 语音识别与上下文自动翻译
- **本地离线 ASR**：支持 [Faster-Whisper-XXL](https://github.com/Purfview/whisper-standalone-win/releases) 独立程序或本地 `faster-whisper` Python 环境，支持 CUDA / CPU 推理精度配置、实时进度条、可选说话人分离（`pyannote_v3.1` / `reverb_v1`）以及单句局部重识别。
- **高缓存命中上下文翻译**：兼容任意 OpenAI `/chat/completions` 接口（本地 Ollama / vLLM 或远程 API），支持术语表对照与角色名注入；采用「不可变完整剧本前缀 + 追加式多轮对话」架构，兼顾完整前后文语境与 Prompt / KV Cache 命中率，每批自动落盘且不覆盖已确认译文。

### 样式排版与安全导出
- **Figma 风格三级级联样式**：支持「全部字幕 → 按角色 → 当前字幕」三级样式覆盖，精细调整中日文字体、字号、字重、颜色、描边、安全边距与顺序，支持**满宽**或**紧贴文字**半透明底框并在 ASS 导出与压制中以 Layer-0 矢量底框真实渲染。
- **非破坏式导出与归档**：ASS 导出自动冻结修订快照可随时回溯下载；压制成品视频自动附加短时间戳后缀（`YYMMDD-HHMMSS`），绝不覆盖源视频；支持 JSON / ASS 导入与项目包导出。

## 快速开始

### 环境要求
- **运行时**：Windows 10 / 11 + 现代浏览器；媒体探测、波形提取、验收帧与压制需安装 [FFmpeg](https://ffmpeg.org/download.html)（含 `ffprobe`）。
- **源码构建**：[Go 1.24.4+](https://go.dev/dl/)、Node.js（`^22.18.0 || ^24.11.0 || >=26.0.0`）、`pnpm` 与 `vite-plus`（`vp`）。

### Windows 独立运行

在仓库根目录双击 `Start-SubtitleWorkbench.cmd`，或手动构建发布包：

```powershell
pnpm install --frozen-lockfile
vp run release:windows
```

构建完成后会在 `dist/SubtitleWorkbench/` 生成独立发布目录，包含单个 `SubtitleWorkbench.exe`（内嵌前端、API 与 SQLite）与启动脚本，默认监听 `http://127.0.0.1:8765`。

- **默认数据目录**：`%LOCALAPPDATA%\SubtitleWorkbench\`（包含 `app.sqlite`、`logs/`、`projects/`）。
- **便携模式**：在发布目录运行以下命令，将数据保存在当前目录：

```powershell
.\SubtitleWorkbench.exe -open -data .\data
```

### 源码开发模式

```powershell
pnpm install --frozen-lockfile
vp run dev
```

`vp run dev` 会同时启动 Go 后端与带热更新的 Vue 前端（`http://127.0.0.1:5173`），开发数据独立存放于 `.dev-data.local/`。

### 测试与检查

```powershell
vp run typecheck
go test ./...
go vet ./...
```

## 外部工具与模型配置

进入右上角 **设置** 页面，可通过 Windows 原生文件/文件夹选择器配置以下外部依赖（均为可选，按需启用）：

| 功能模块 | 所需工具 / 服务 | 官方获取渠道 |
| --- | --- | --- |
| 媒体探测、波形、验收帧与压制 | FFmpeg & ffprobe | [FFmpeg 官方下载](https://ffmpeg.org/download.html) |
| 本地离线语音识别 | Faster-Whisper-XXL 或 `faster-whisper` Python | [Faster-Whisper-XXL Releases](https://github.com/Purfview/whisper-standalone-win/releases) |
| Whisper 识别模型 | 本地 CTranslate2 格式模型目录 | [Systran faster-whisper 模型合集](https://huggingface.co/collections/Systran/faster-whisper)（推荐 [large-v2](https://huggingface.co/Systran/faster-whisper-large-v2) / [large-v3](https://huggingface.co/Systran/faster-whisper-large-v3)） |
| 自动翻译 | 本地 Ollama / vLLM 或远程 OpenAI 兼容 API | 在「设置 → 自动翻译」填写 Base URL、模型名、API Key 与术语表 |

## 数据安全与隐私

- **仅限本机访问**：后端服务固定监听 `127.0.0.1`，不向局域网或公网暴露端口，并对写接口执行同源与会话校验。
- **敏感信息保护**：翻译 API Key 仅保存于本机 SQLite，前端接口不回显明文，也不会写入运行日志。
- **原文件只读**：源媒体仅按路径引用，压制与导出均先写临时文件再原子落盘，绝不覆盖原始视频。
- **离线优先**：除用户主动配置远程翻译接口外，所有识别、校对、预览、导出与压制均完全在本机离线完成。

## JSON 导入格式

支持导入 UTF-8 编码的 JSON 数组（或 `.ass` 字幕文件），时间单位为整数毫秒；省略显示区间时默认沿用语音区间，省略 `id` 时自动生成：

```json
[
  {
    "id": "cue-1",
    "speech_start_ms": 1000,
    "speech_end_ms": 2500,
    "display_start_ms": 1000,
    "display_end_ms": 2800,
    "speaker": "角色A",
    "source_text": "こんにちは。",
    "target_text": "你好。",
    "review": { "source": "pending", "translation": "pending", "speaker": "pending" }
  }
]
```

## 目录结构

```text
SubtitleWorkbench/
├── apps/
│   ├── server/          # Go 后端：HTTP API、SQLite、FFmpeg、ASR、翻译引擎、ASS 编译、滚动日志
│   └── web/             # Vue 3 + TypeScript + UnoCSS (presetWind4) 前端工作台
├── docs/                # 设计文档、技术方案与界面预览图
├── scripts/             # Windows 构建与一键启动脚本
├── DESIGN.md            # 界面视觉与交互规范
└── LICENSE              # MIT 开源协议
```

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
