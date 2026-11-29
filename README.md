# 字幕工作台

在 Windows 上本地运行的双语字幕校对工具。前端使用 Vue 3、TypeScript、Vite+ 和 Kubai Icons，Go 后端提供本地 API 和 SQLite 持久化。

## 当前可用

- 从本机媒体的绝对路径创建项目。ffprobe 读取时长、尺寸和音视频编码，浏览器通过项目 ID 播放可解码的素材并支持拖动定位。
- 手工添加、编辑和移除字幕，或追加导入 JSON。分别保存语音区间、显示区间、原文、译文、角色与审核状态。原文变动后，未同步修改的译文标为可能过期。
- 设置中检测 FFmpeg、ffprobe 的版本和路径。校对时可调整中日文的字号和字幕块底部锚点。
- 每次 ASS 导出都冻结当前字幕与样式，保存独立的导出记录。重开应用后可下载原有修订。源媒体仍引用原路径。

后续阶段包括 ASS 导入、媒体上传与转码代理、自动转写、说话人分离、翻译适配器，以及基于 FFmpeg 的验收预览、压制和任务队列。当前预览由浏览器绘制，ASS 的字体和换行以 libass 渲染为准。

## Windows 独立运行

构建前准备 `vp`、Go 1.24.4 或更新版本。Vite+ 使用 Node.js 22.18+、24.11+ 或 26+（对应受支持主版本）。媒体探测需安装 ffprobe，或在界面设置其绝对路径。

```powershell
vp install --frozen-lockfile
vp run release:windows
```

构建输出为 `dist/SubtitleWorkbench/`。双击其中的 `Start-SubtitleWorkbench.cmd`，打开 `http://127.0.0.1:8765`。发行目录中的 EXE 已内嵌前端和 SQLite，运行时只需浏览器和媒体工具。默认数据位置为 `%LOCALAPPDATA%\SubtitleWorkbench\app.sqlite`。若需便携运行，可在该目录打开终端并运行：

```powershell
.\SubtitleWorkbench.exe -open -data .\data
```

关闭启动窗口会结束服务。再次启动后可恢复已保存的项目、审核状态与导出记录。

## 开发

```powershell
vp install --frozen-lockfile
vp run api    # 终端 1，Go API / 8765
vp dev        # 终端 2，Vite 前端 / 5173
```

打开 `http://127.0.0.1:5173`。开发模式也会使用系统数据目录；如需单独的数据，可将 `vp run api` 替换为 `go run ./apps/server -dev-origin http://127.0.0.1:5173 -data ./.dev-data.local`。

```powershell
vp check
vp run typecheck
go test ./...
go vet ./...
```

## JSON 导入格式

导入 UTF-8 JSON 数组，时间单位为整数毫秒。省略显示时间时沿用语音时间，省略 ID 时自动生成。ID 在同一个项目内须唯一。

```json
[
  {
    "id": "cue-1",
    "speech_start_ms": 1000,
    "speech_end_ms": 2500,
    "display_start_ms": 1000,
    "display_end_ms": 2800,
    "speaker": "示例角色",
    "source_text": "こんにちは。",
    "target_text": "你好。",
    "review": { "source": "pending", "translation": "pending", "speaker": "pending" }
  }
]
```

ASS 将时间统一四舍五入到厘秒，共用边界保持一致。导出时正文中的反斜杠和花括号转成全角，以免被解释成 ASS 控制字符。原始文本保存在项目和修订快照中。

## 仓库结构

- `apps/web/` 存放 Vue 工作区和界面样式。
- `apps/server/` 存放 Go API、媒体探测、SQLite 和 ASS 编译。
- `scripts/` 存放 Windows 构建与启动脚本。
- [技术方案](docs/本地双语字幕工作台_技术方案.md)、[独立运行流程](docs/字幕工作台_独立运行与复用流程_v3.md) 和 [界面规范](DESIGN.md)。
