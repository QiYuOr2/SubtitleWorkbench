package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type api struct {
	store     store
	runner    *jobRunner
	logger    *appLogger
	host      string
	devOrigin string
	token     string
}

func (a api) routes(assets fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, http.StatusOK, map[string]string{"app": appID, "status": "ready"})
	})
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		send(w, http.StatusOK, map[string]string{"token": a.token})
	})
	mux.HandleFunc("GET /api/projects", a.list)
	mux.HandleFunc("POST /api/projects", a.create)
	mux.HandleFunc("GET /api/projects/{id}", a.get)
	mux.HandleFunc("PUT /api/projects/{id}", a.edit)
	mux.HandleFunc("DELETE /api/projects/{id}", a.deleteProject)
	mux.HandleFunc("GET /api/projects/{id}/bundle", a.downloadBundle)
	mux.HandleFunc("POST /api/projects/{id}/retranscribe-cue", a.retranscribeCue)
	mux.HandleFunc("GET /api/media/{id}", a.media)
	mux.HandleFunc("GET /api/media/{id}/waveform", a.waveform)
	mux.HandleFunc("GET /api/projects/{id}/exports", a.exports)
	mux.HandleFunc("POST /api/projects/{id}/exports", a.createExport)
	mux.HandleFunc("GET /api/exports/{id}", a.download)
	mux.HandleFunc("GET /api/settings", a.settings)
	mux.HandleFunc("PUT /api/settings", a.updateSettings)
	mux.HandleFunc("POST /api/tools/check", a.check)
	mux.HandleFunc("POST /api/system/pick-path", a.pickPath)
	mux.HandleFunc("GET /api/projects/{id}/jobs", a.listJobs)
	mux.HandleFunc("POST /api/projects/{id}/jobs", a.createJob)
	mux.HandleFunc("GET /api/jobs/{id}", a.getJob)
	mux.HandleFunc("POST /api/jobs/{id}/cancel", a.cancelJob)
	mux.HandleFunc("POST /api/projects/{id}/preview-frame", a.previewFrame)
	mux.HandleFunc("GET /api/logs", a.getLogs)
	mux.HandleFunc("GET /api/logs/download", a.downloadLog)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "未知接口")
	})
	if assets != nil {
		static := http.FileServer(http.FS(assets))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				fail(w, http.StatusMethodNotAllowed, "请求方法不受支持")
				return
			}
			if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			}
			static.ServeHTTP(w, r)
		})
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host {
			fail(w, http.StatusForbidden, "请求地址不受支持")
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			origin := r.Header.Get("Origin")
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" ||
				(origin != "" && origin != "http://"+a.host && origin != a.devOrigin) {
				fail(w, http.StatusForbidden, "请求来源不受支持")
				return
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead &&
				subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Workbench-Session")), []byte(a.token)) != 1 {
				fail(w, http.StatusForbidden, "本地会话已失效，请刷新页面")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func send(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Print(err)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	send(w, status, map[string]string{"error": message})
}

func (a api) internal(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "找不到该记录")
		return
	}
	log.Print(err)
	a.logger.Error("api", "内部错误：%v", err)
	fail(w, http.StatusInternalServerError, "本地服务无法完成操作")
}

func readJSON(w http.ResponseWriter, r *http.Request, dest any) bool {
	defer r.Body.Close()
	reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	reader.DisallowUnknownFields()
	if err := reader.Decode(dest); err != nil {
		fail(w, http.StatusBadRequest, "请求格式有误或超出 8 MB")
		return false
	}
	if err := reader.Decode(new(any)); err != io.EOF {
		fail(w, http.StatusBadRequest, "请求须包含单一 JSON 对象")
		return false
	}
	return true
}

func (a api) list(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.list()
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, items)
}

func (a api) create(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
		Path string `json:"media_path"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	path := strings.TrimSpace(input.Path)
	if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
		path = path[1 : len(path)-1]
	}
	name := strings.TrimSpace(input.Name)
	if len(name) > 240 {
		fail(w, http.StatusBadRequest, "项目名称过长")
		return
	}
	config, err := a.store.settings()
	if err != nil {
		a.internal(w, err)
		return
	}
	info, err := probe(r.Context(), config.FFprobe, path)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if name == "" {
		name = strings.TrimSuffix(info.Name, filepath.Ext(info.Name))
		if name == "" {
			name = info.Name
		}
	}
	item := project{ID: randomID(), Name: name, Media: info, Revision: 1, Cues: []cue{}, Speakers: []speakerProfile{}, Style: defaultStyle(info.Height)}
	if err := a.store.create(item, path); err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusCreated, item)
}

func (a api) get(w http.ResponseWriter, r *http.Request) {
	item, _, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, item)
}

func conflict(w http.ResponseWriter) {
	fail(w, http.StatusConflict, "项目已有更新，请重新打开后再继续编辑")
}

func (a api) edit(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int              `json:"revision"`
		Cues     []cue            `json:"cues"`
		Speakers []speakerProfile `json:"speakers"`
		Style    style            `json:"style"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if err := validateEdit(input.Cues, &input.Style, input.Speakers); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	item, _, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	if input.Revision != item.Revision {
		conflict(w)
		return
	}
	previous := make(map[string]cue, len(item.Cues))
	for _, cue := range item.Cues {
		previous[cue.ID] = cue
	}
	for index, edited := range input.Cues {
		if old, exists := previous[edited.ID]; exists && old.Source != edited.Source &&
			edited.Target == old.Target && old.Target != "" {
			input.Cues[index].Review.Translation = "stale"
		}
	}
	item.Revision++
	item.Cues, item.Style = input.Cues, input.Style
	if input.Speakers != nil {
		item.Speakers = input.Speakers
	}
	updated, err := a.store.update(item)
	if err != nil {
		a.internal(w, err)
		return
	}
	if !updated {
		conflict(w)
		return
	}
	send(w, http.StatusOK, item)
}

func (a api) media(w http.ResponseWriter, r *http.Request) {
	item, path, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	servePath := path
	if r.URL.Query().Get("source") != "1" && a.runner != nil {
		if proxy := proxyVideoPath(a.runner.dataDir, item.ID); proxy != "" {
			if info, statErr := os.Stat(proxy); statErr == nil && info.Mode().IsRegular() {
				servePath = proxy
			}
		}
	}
	file, err := os.Open(servePath)
	if err != nil {
		fail(w, http.StatusNotFound, "找不到项目的媒体文件")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, http.StatusNotFound, "找不到项目的媒体文件")
		return
	}
	kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(servePath)))
	if !strings.HasPrefix(kind, "audio/") && !strings.HasPrefix(kind, "video/") {
		kind = "application/octet-stream"
	}
	w.Header().Set("Content-Type", kind)
	http.ServeContent(w, r, item.Media.Name, info.ModTime(), file)
}

func (a api) exports(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.exports(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, items)
}

func (a api) createExport(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Revision int `json:"revision"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	item, _, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	if item.Revision != input.Revision {
		conflict(w)
		return
	}
	hasEvent := false
	for _, cue := range item.Cues {
		if strings.TrimSpace(cue.Source+cue.Target) != "" {
			if quantizeCentiseconds(cue.DisplayStart) >= quantizeCentiseconds(cue.DisplayEnd) {
				fail(w, http.StatusUnprocessableEntity, "存在量化到厘秒后长度为零的字幕，请延长显示区间")
				return
			}
			hasEvent = true
		}
	}
	if !hasEvent {
		fail(w, http.StatusUnprocessableEntity, "至少需要一条有文本的字幕")
		return
	}
	id := randomID()
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, item.Name)
	if characters := []rune(name); len(characters) > 80 {
		name = string(characters[:80])
	}
	name = strings.Trim(name, " .")
	if name == "" {
		name = "subtitle"
	}
	output := export{ID: id, Revision: item.Revision, Name: fmt.Sprintf("%s_r%d_%s.ass", name, item.Revision, id[:8]), Created: now()}
	saved, err := a.store.saveExport(item, output)
	if err != nil {
		a.internal(w, err)
		return
	}
	if !saved {
		conflict(w)
		return
	}
	send(w, http.StatusCreated, output)
}

func (a api) download(w http.ResponseWriter, r *http.Request) {
	name, data, err := a.store.download(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	if r.Method != http.MethodHead {
		w.Write(data)
	}
}

func sanitizeSettings(value settings) settings {
	value.TranslateKeySet = strings.TrimSpace(value.TranslateAPIKey) != ""
	value.TranslateAPIKey = ""
	return value
}

func (a api) settings(w http.ResponseWriter, r *http.Request) {
	value, err := a.store.settings()
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, sanitizeSettings(value))
}

func (a api) updateSettings(w http.ResponseWriter, r *http.Request) {
	var value settings
	if !readJSON(w, r, &value) {
		return
	}
	value.FFmpeg = strings.TrimSpace(value.FFmpeg)
	value.FFprobe = strings.TrimSpace(value.FFprobe)
	value.ASRPython = strings.TrimSpace(value.ASRPython)
	value.ASRXXLPath = strings.TrimSpace(value.ASRXXLPath)
	value.ASRModelDir = strings.TrimSpace(value.ASRModelDir)
	value.ExportDir = strings.TrimSpace(value.ExportDir)
	value.TranslateBaseURL = strings.TrimSpace(value.TranslateBaseURL)
	value.TranslateModel = strings.TrimSpace(value.TranslateModel)
	value.TranslateAPIKey = strings.TrimSpace(value.TranslateAPIKey)
	if value.TranslateAPIKey == "" {
		if existing, err := a.store.settings(); err == nil {
			value.TranslateAPIKey = existing.TranslateAPIKey
		}
	}
	normalizeSettings(&value)
	for _, path := range []string{value.FFmpeg, value.FFprobe, value.ASRPython, value.ASRXXLPath, value.ASRModelDir, value.ExportDir} {
		if path != "" && !filepath.IsAbs(path) {
			fail(w, http.StatusBadRequest, "工具和模型路径须为绝对路径，留空则使用默认或 PATH")
			return
		}
	}
	if err := a.store.setSettings(value); err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, sanitizeSettings(value))
}

func (a api) check(w http.ResponseWriter, r *http.Request) {
	var value settings
	if !readJSON(w, r, &value) {
		return
	}
	value.FFmpeg = strings.TrimSpace(value.FFmpeg)
	value.FFprobe = strings.TrimSpace(value.FFprobe)
	value.ASRPython = strings.TrimSpace(value.ASRPython)
	value.ASRXXLPath = strings.TrimSpace(value.ASRXXLPath)
	value.ASRModelDir = strings.TrimSpace(value.ASRModelDir)
	send(w, http.StatusOK, []toolStatus{
		checkTool(r.Context(), "ffmpeg", value.FFmpeg),
		checkTool(r.Context(), "ffprobe", value.FFprobe),
		checkASREngine(r.Context(), value),
		checkModelDir(value.ASRModelDir),
	})
}

func (a api) pickPath(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Kind   string `json:"kind"`
		Preset string `json:"preset"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if input.Kind != "file" && input.Kind != "folder" {
		fail(w, http.StatusBadRequest, "不支持的选择类型")
		return
	}
	if input.Preset != "" && input.Preset != "media" && input.Preset != "exe" {
		fail(w, http.StatusBadRequest, "不支持的文件过滤类型")
		return
	}
	selected, err := pickSystemPath(r.Context(), input.Kind, input.Preset)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	send(w, http.StatusOK, map[string]string{"path": selected})
}

func (a api) listJobs(w http.ResponseWriter, r *http.Request) {
	items, err := a.store.listJobs(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, items)
}

func (a api) createJob(w http.ResponseWriter, r *http.Request) {
	if a.runner == nil {
		fail(w, http.StatusServiceUnavailable, "后台任务服务尚未初始化")
		return
	}
	var input struct {
		Kind         string `json:"kind"`
		StartMS      int64  `json:"start_ms"`
		EndMS        int64  `json:"end_ms"`
		ReplaceCueID string `json:"replace_cue_id"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	var (
		item job
		err  error
	)
	if input.Kind == "transcribe_range" {
		item, err = a.runner.enqueueRange(r.PathValue("id"), input.StartMS, input.EndMS, input.ReplaceCueID)
	} else {
		item, err = a.runner.enqueue(r.PathValue("id"), input.Kind)
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			a.internal(w, err)
			return
		}
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	send(w, http.StatusCreated, item)
}

func (a api) getJob(w http.ResponseWriter, r *http.Request) {
	item, err := a.store.getJob(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, item)
}

func (a api) cancelJob(w http.ResponseWriter, r *http.Request) {
	if a.runner == nil {
		fail(w, http.StatusServiceUnavailable, "后台任务服务尚未初始化")
		return
	}
	item, err := a.runner.cancel(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	send(w, http.StatusOK, item)
}

func (a api) waveform(w http.ResponseWriter, r *http.Request) {
	item, path, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	var cachePath string
	if a.runner != nil && a.runner.dataDir != "" {
		cacheDir := filepath.Join(a.runner.dataDir, "projects", item.ID, "artifacts")
		_ = os.MkdirAll(cacheDir, 0700)
		cachePath = filepath.Join(cacheDir, "waveform_4k.json")
		if cached, err := os.ReadFile(cachePath); err == nil {
			var payload struct {
				Peaks []float64 `json:"peaks"`
			}
			if json.Unmarshal(cached, &payload) == nil && len(payload.Peaks) > 0 {
				send(w, http.StatusOK, payload)
				return
			}
		}
	}
	cfg, err := a.store.settings()
	if err != nil {
		a.internal(w, err)
		return
	}
	peaks, err := computeWaveform(r.Context(), cfg.FFmpeg, path, 4000)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	payload := map[string]any{"peaks": peaks}
	if cachePath != "" {
		if encoded, err := json.Marshal(payload); err == nil {
			_ = os.WriteFile(cachePath, encoded, 0600)
		}
	}
	send(w, http.StatusOK, payload)
}

func (a api) previewFrame(w http.ResponseWriter, r *http.Request) {
	var input struct {
		TimeMS   int64            `json:"time_ms"`
		Style    *style           `json:"style,omitempty"`
		Speakers []speakerProfile `json:"speakers,omitempty"`
		Cues     []cue            `json:"cues,omitempty"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	item, mediaPath, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	if input.Style != nil {
		item.Style = *input.Style
	}
	if input.Speakers != nil {
		item.Speakers = input.Speakers
	}
	if input.Cues != nil {
		item.Cues = input.Cues
	}
	if item.Media.VideoCodec == "" {
		fail(w, http.StatusUnprocessableEntity, "当前项目没有视频轨，无法生成验收帧")
		return
	}
	cfg, err := a.store.settings()
	if err != nil {
		a.internal(w, err)
		return
	}
	dataDir := ""
	if a.runner != nil {
		dataDir = a.runner.dataDir
	}
	pngBytes, err := renderPreviewFrame(r.Context(), cfg.FFmpeg, dataDir, mediaPath, item, input.TimeMS)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", fmt.Sprint(len(pngBytes)))
	w.WriteHeader(http.StatusOK)
	w.Write(pngBytes)
}

func (a api) deleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.store.deleteProject(id); err != nil {
		a.internal(w, err)
		return
	}
	if a.runner != nil && a.runner.dataDir != "" {
		_ = os.RemoveAll(filepath.Join(a.runner.dataDir, "projects", id))
	}
	send(w, http.StatusOK, map[string]string{"deleted": id})
}

func (a api) downloadBundle(w http.ResponseWriter, r *http.Request) {
	item, _, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	data, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		a.internal(w, err)
		return
	}
	name := strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, item.Name)
	name = strings.Trim(name, " .")
	if name == "" {
		name = "project"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprintf("%s_r%d_project.json", name, item.Revision)}))
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	if r.Method != http.MethodHead {
		w.Write(data)
	}
}

func (a api) retranscribeCue(w http.ResponseWriter, r *http.Request) {
	var input struct {
		StartMS int64 `json:"start_ms"`
		EndMS   int64 `json:"end_ms"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	item, mediaPath, err := a.store.project(r.PathValue("id"))
	if err != nil {
		a.internal(w, err)
		return
	}
	cfg, err := a.store.settings()
	if err != nil {
		a.internal(w, err)
		return
	}
	dataDir := ""
	if a.runner != nil {
		dataDir = a.runner.dataDir
	}
	candidate, err := retranscribeCueClip(r.Context(), cfg, dataDir, item.ID, mediaPath, input.StartMS, input.EndMS)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	send(w, http.StatusOK, map[string]string{"candidate": candidate})
}

func (a api) getLogs(w http.ResponseWriter, r *http.Request) {
	dir, file, entries := a.logger.snapshot(300)
	send(w, http.StatusOK, map[string]any{
		"log_dir":  dir,
		"log_file": file,
		"entries":  entries,
	})
}

func (a api) downloadLog(w http.ResponseWriter, r *http.Request) {
	path := a.logger.currentFilePath()
	if path == "" {
		fail(w, http.StatusNotFound, "暂无日志文件")
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fail(w, http.StatusNotFound, "暂无日志文件")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	w.Header().Set("Content-Length", fmt.Sprint(len(data)))
	if r.Method != http.MethodHead {
		w.Write(data)
	}
}
