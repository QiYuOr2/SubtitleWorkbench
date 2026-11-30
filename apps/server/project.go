package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type media struct {
	Name       string `json:"name"`
	DurationMS int64  `json:"duration_ms"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	VideoCodec string `json:"video_codec"`
	AudioCodec string `json:"audio_codec"`
}

type review struct {
	Source      string `json:"source"`
	Translation string `json:"translation"`
	Speaker     string `json:"speaker"`
}

type cue struct {
	ID            string         `json:"id"`
	SpeechStart   int64          `json:"speech_start_ms"`
	SpeechEnd     int64          `json:"speech_end_ms"`
	DisplayStart  int64          `json:"display_start_ms"`
	DisplayEnd    int64          `json:"display_end_ms"`
	Source        string         `json:"source_text"`
	Target        string         `json:"target_text"`
	Speaker       string         `json:"speaker"`
	Locked        bool           `json:"locked,omitempty"`
	StyleOverride *styleOverride `json:"style_override,omitempty"`
	Review        review         `json:"review"`
}

type style struct {
	TargetFont          string `json:"target_font"`
	TargetSize          int    `json:"target_size"`
	TargetWeight        int    `json:"target_weight"`
	TargetColor         string `json:"target_color"`
	SourceFont          string `json:"source_font"`
	SourceSize          int    `json:"source_size"`
	SourceWeight        int    `json:"source_weight"`
	SourceColor         string `json:"source_color"`
	Order               string `json:"order"`
	BottomAnchor        int    `json:"bottom_anchor"`
	ShowBox             bool   `json:"show_box"`
	BoxMode             string `json:"box_mode"`
	BoxOpacity          int    `json:"box_opacity"`
	OutlineWidth        int    `json:"outline_width"`
	SafeMarginPct       int    `json:"safe_margin_pct"`
	StripTrailingPeriod bool   `json:"strip_trailing_period"`
	ShowSpeakerPrefix   bool   `json:"show_speaker_prefix"`
	UseSpeakerColor     bool   `json:"use_speaker_color"`
}

type styleOverride struct {
	TargetFont          *string `json:"target_font,omitempty"`
	TargetSize          *int    `json:"target_size,omitempty"`
	TargetWeight        *int    `json:"target_weight,omitempty"`
	TargetColor         *string `json:"target_color,omitempty"`
	SourceFont          *string `json:"source_font,omitempty"`
	SourceSize          *int    `json:"source_size,omitempty"`
	SourceWeight        *int    `json:"source_weight,omitempty"`
	SourceColor         *string `json:"source_color,omitempty"`
	Order               *string `json:"order,omitempty"`
	BottomAnchor        *int    `json:"bottom_anchor,omitempty"`
	ShowBox             *bool   `json:"show_box,omitempty"`
	BoxMode             *string `json:"box_mode,omitempty"`
	BoxOpacity          *int    `json:"box_opacity,omitempty"`
	OutlineWidth        *int    `json:"outline_width,omitempty"`
	SafeMarginPct       *int    `json:"safe_margin_pct,omitempty"`
	StripTrailingPeriod *bool   `json:"strip_trailing_period,omitempty"`
	ShowSpeakerPrefix   *bool   `json:"show_speaker_prefix,omitempty"`
	UseSpeakerColor     *bool   `json:"use_speaker_color,omitempty"`
}

func mergeStyle(base style, overrides ...*styleOverride) style {
	result := base
	for _, ov := range overrides {
		if ov == nil {
			continue
		}
		if ov.TargetFont != nil && strings.TrimSpace(*ov.TargetFont) != "" {
			result.TargetFont = *ov.TargetFont
		}
		if ov.TargetSize != nil {
			result.TargetSize = *ov.TargetSize
		}
		if ov.TargetWeight != nil {
			result.TargetWeight = *ov.TargetWeight
		}
		if ov.TargetColor != nil && isHexColor(*ov.TargetColor) {
			result.TargetColor = *ov.TargetColor
		}
		if ov.SourceFont != nil && strings.TrimSpace(*ov.SourceFont) != "" {
			result.SourceFont = *ov.SourceFont
		}
		if ov.SourceSize != nil {
			result.SourceSize = *ov.SourceSize
		}
		if ov.SourceWeight != nil {
			result.SourceWeight = *ov.SourceWeight
		}
		if ov.SourceColor != nil && isHexColor(*ov.SourceColor) {
			result.SourceColor = *ov.SourceColor
		}
		if ov.Order != nil && (*ov.Order == "zh-top" || *ov.Order == "ja-top") {
			result.Order = *ov.Order
		}
		if ov.BottomAnchor != nil {
			result.BottomAnchor = *ov.BottomAnchor
		}
		if ov.ShowBox != nil {
			result.ShowBox = *ov.ShowBox
		}
		if ov.BoxMode != nil && (*ov.BoxMode == "full" || *ov.BoxMode == "fit") {
			result.BoxMode = *ov.BoxMode
		}
		if ov.BoxOpacity != nil {
			result.BoxOpacity = *ov.BoxOpacity
		}
		if ov.OutlineWidth != nil {
			result.OutlineWidth = *ov.OutlineWidth
		}
		if ov.SafeMarginPct != nil {
			result.SafeMarginPct = *ov.SafeMarginPct
		}
		if ov.StripTrailingPeriod != nil {
			result.StripTrailingPeriod = *ov.StripTrailingPeriod
		}
		if ov.ShowSpeakerPrefix != nil {
			result.ShowSpeakerPrefix = *ov.ShowSpeakerPrefix
		}
		if ov.UseSpeakerColor != nil {
			result.UseSpeakerColor = *ov.UseSpeakerColor
		}
	}
	normalizeStyle(&result)
	return result
}

type speakerProfile struct {
	ID            string         `json:"id"`
	ZhName        string         `json:"zh_name"`
	JaName        string         `json:"ja_name"`
	Color         string         `json:"color"`
	StyleOverride *styleOverride `json:"style_override,omitempty"`
}

type project struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Media    media            `json:"media"`
	Revision int              `json:"revision"`
	Cues     []cue            `json:"cues"`
	Speakers []speakerProfile `json:"speakers"`
	Style    style            `json:"style"`
}

type settings struct {
	FFmpeg            string `json:"ffmpeg"`
	FFprobe           string `json:"ffprobe"`
	ASREngine         string `json:"asr_engine"`
	ASRPython         string `json:"asr_python"`
	ASRXXLPath        string `json:"asr_xxl_path"`
	ASRModelDir       string `json:"asr_model_dir"`
	ASRLanguage       string `json:"asr_language"`
	ASRDevice         string `json:"asr_device"`
	ASRComputeType    string `json:"asr_compute_type"`
	ASRDiarize        string `json:"asr_diarize"`
	TranslateBaseURL  string `json:"translate_base_url"`
	TranslateModel    string `json:"translate_model"`
	TranslateAPIKey   string `json:"translate_api_key,omitempty"`
	TranslateKeySet   bool   `json:"translate_api_key_set,omitempty"`
	TranslateGlossary string `json:"translate_glossary"`
	ExportDir         string `json:"export_dir"`
}

type export struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Name     string `json:"name"`
	Created  string `json:"created_at"`
}

type job struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Stage     string `json:"stage"`
	Progress  int    `json:"progress"`
	Message   string `json:"message"`
	Log       string `json:"log"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func normalizeSettings(s *settings) {
	if s.ASREngine != "faster-whisper-python" && s.ASREngine != "faster-whisper-xxl" {
		s.ASREngine = "faster-whisper-xxl"
	}
	if s.ASRLanguage == "" {
		s.ASRLanguage = "ja"
	}
	if s.ASRDevice == "" {
		s.ASRDevice = "cpu"
	}
	if s.ASRComputeType == "" {
		s.ASRComputeType = "int8"
	}
	if s.ASRDiarize != "pyannote_v3.1" && s.ASRDiarize != "reverb_v1" {
		s.ASRDiarize = ""
	}
}

func defaultStyle(videoHeight int) style {
	s := style{
		TargetFont:    "Microsoft YaHei",
		TargetSize:    52,
		TargetWeight:  600,
		TargetColor:   "#FFFFFF",
		SourceFont:    "Yu Gothic",
		SourceSize:    38,
		SourceWeight:  400,
		SourceColor:   "#E5E7EB",
		Order:         "zh-top",
		BottomAnchor:  92,
		ShowBox:       true,
		BoxMode:       "full",
		BoxOpacity:    68,
		OutlineWidth:  2,
		SafeMarginPct: 5,
	}
	if videoHeight != 0 {
		s.TargetSize = min(200, max(16, videoHeight*52/1080))
		s.SourceSize = min(200, max(12, videoHeight*38/1080))
	}
	return s
}

func normalizeStyle(s *style) {
	if strings.TrimSpace(s.TargetFont) == "" {
		s.TargetFont = "Microsoft YaHei"
	}
	if strings.TrimSpace(s.TargetColor) == "" {
		s.TargetColor = "#FFFFFF"
	}
	if strings.TrimSpace(s.SourceFont) == "" {
		s.SourceFont = "Yu Gothic"
	}
	if strings.TrimSpace(s.SourceColor) == "" {
		s.SourceColor = "#E5E7EB"
	}
	if s.Order == "" {
		s.Order = "zh-top"
	}
	if s.BoxMode != "fit" {
		s.BoxMode = "full"
	}
	if s.TargetWeight == 0 {
		s.TargetWeight = 600
	}
	if s.SourceWeight == 0 {
		s.SourceWeight = 400
	}
	if s.SafeMarginPct == 0 {
		s.SafeMarginPct = 5
	}
}

func normalizeProject(item *project) {
	if item.Cues == nil {
		item.Cues = []cue{}
	}
	if item.Speakers == nil {
		item.Speakers = []speakerProfile{}
	}
	normalizeStyle(&item.Style)
}

func isHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		c := value[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

type store struct{ db *sql.DB }

func openStore(path string) (store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return store{}, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		PRAGMA foreign_keys = ON;
		PRAGMA journal_mode = WAL;
		PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, media_path TEXT NOT NULL,
			revision INTEGER NOT NULL, updated_at TEXT NOT NULL, document BLOB NOT NULL
		);
		CREATE TABLE IF NOT EXISTS exports (
			id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
			revision INTEGER NOT NULL, name TEXT NOT NULL, created_at TEXT NOT NULL,
			snapshot BLOB NOT NULL, ass BLOB NOT NULL
		);
		CREATE TABLE IF NOT EXISTS settings (
			id INTEGER PRIMARY KEY CHECK (id = 1), document BLOB NOT NULL
		);
		CREATE TABLE IF NOT EXISTS jobs (
			id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
			kind TEXT NOT NULL, status TEXT NOT NULL, stage TEXT NOT NULL,
			progress INTEGER NOT NULL DEFAULT 0,
			message TEXT NOT NULL, log TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		);
		UPDATE jobs
		SET status = 'interrupted', stage = 'interrupted', message = '服务重启导致任务中断，请重新发起', updated_at = ?
		WHERE status IN ('queued', 'running', 'validating');
	`, now())
	if err != nil {
		db.Close()
		return store{}, err
	}
	_, _ = db.Exec("ALTER TABLE jobs ADD COLUMN progress INTEGER NOT NULL DEFAULT 0")
	return store{db}, nil
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (s store) list() ([]project, error) {
	rows, err := s.db.Query("SELECT id, name, revision FROM projects ORDER BY updated_at DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []project{}
	for rows.Next() {
		var item project
		if err := rows.Scan(&item.ID, &item.Name, &item.Revision); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s store) project(id string) (project, string, error) {
	var item project
	var data []byte
	var path string
	err := s.db.QueryRow("SELECT document, media_path FROM projects WHERE id = ?", id).Scan(&data, &path)
	if err != nil {
		return item, "", err
	}
	if err := json.Unmarshal(data, &item); err != nil {
		return item, "", err
	}
	normalizeProject(&item)
	return item, path, nil
}

func (s store) create(item project, path string) error {
	normalizeProject(&item)
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO projects VALUES (?, ?, ?, ?, ?, ?)",
		item.ID, item.Name, path, item.Revision, now(), data)
	return err
}

func (s store) deleteProject(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM exports WHERE project_id = ?", id); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM jobs WHERE project_id = ?", id); err != nil {
		return err
	}
	res, err := tx.Exec("DELETE FROM projects WHERE id = ?", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s store) update(item project) (bool, error) {
	normalizeProject(&item)
	data, err := json.Marshal(item)
	if err != nil {
		return false, err
	}
	result, err := s.db.Exec("UPDATE projects SET document = ?, revision = ?, updated_at = ? WHERE id = ? AND revision = ?",
		data, item.Revision, now(), item.ID, item.Revision-1)
	if err != nil {
		return false, err
	}
	matched, err := result.RowsAffected()
	return matched == 1, err
}

func (s store) settings() (settings, error) {
	var result settings
	var data []byte
	err := s.db.QueryRow("SELECT document FROM settings WHERE id = 1").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		normalizeSettings(&result)
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	normalizeSettings(&result)
	return result, nil
}

func (s store) setSettings(value settings) error {
	normalizeSettings(&value)
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO settings VALUES (1, ?) ON CONFLICT(id) DO UPDATE SET document = excluded.document", data)
	return err
}

func (s store) createJob(item job) error {
	_, err := s.db.Exec(
		"INSERT INTO jobs (id, project_id, kind, status, stage, progress, message, log, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		item.ID, item.ProjectID, item.Kind, item.Status, item.Stage, item.Progress, item.Message, item.Log, item.CreatedAt, item.UpdatedAt,
	)
	return err
}

func (s store) updateJob(item job) error {
	item.UpdatedAt = now()
	_, err := s.db.Exec(
		"UPDATE jobs SET status = ?, stage = ?, progress = ?, message = ?, log = ?, updated_at = ? WHERE id = ?",
		item.Status, item.Stage, item.Progress, item.Message, item.Log, item.UpdatedAt, item.ID,
	)
	return err
}

func (s store) getJob(id string) (job, error) {
	var item job
	err := s.db.QueryRow(
		"SELECT id, project_id, kind, status, stage, progress, message, log, created_at, updated_at FROM jobs WHERE id = ?",
		id,
	).Scan(&item.ID, &item.ProjectID, &item.Kind, &item.Status, &item.Stage, &item.Progress, &item.Message, &item.Log, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

func (s store) listJobs(projectID string) ([]job, error) {
	rows, err := s.db.Query(
		"SELECT id, project_id, kind, status, stage, progress, message, log, created_at, updated_at FROM jobs WHERE project_id = ? ORDER BY created_at DESC LIMIT 20",
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []job{}
	for rows.Next() {
		var item job
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Kind, &item.Status, &item.Stage, &item.Progress, &item.Message, &item.Log, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s store) saveExport(item project, output export) (bool, error) {
	normalizeProject(&item)
	data, err := json.Marshal(item)
	if err != nil {
		return false, err
	}
	result, err := s.db.Exec(`
		INSERT INTO exports (id, project_id, revision, name, created_at, snapshot, ass)
		SELECT ?, id, revision, ?, ?, ?, ? FROM projects WHERE id = ? AND revision = ?`,
		output.ID, output.Name, output.Created, data, []byte(compileASS(item)), item.ID, item.Revision)
	if err != nil {
		return false, err
	}
	matched, err := result.RowsAffected()
	return matched == 1, err
}

func (s store) exports(projectID string) ([]export, error) {
	rows, err := s.db.Query("SELECT id, revision, name, created_at FROM exports WHERE project_id = ? ORDER BY created_at DESC", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []export{}
	for rows.Next() {
		var item export
		if err := rows.Scan(&item.ID, &item.Revision, &item.Name, &item.Created); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s store) download(id string) (string, []byte, error) {
	var name string
	var data []byte
	err := s.db.QueryRow("SELECT name, ass FROM exports WHERE id = ?", id).Scan(&name, &data)
	return name, data, err
}

func validateEdit(cues []cue, layout *style, speakers []speakerProfile) error {
	if cues == nil || len(cues) > 10000 {
		return errors.New("字幕须为数组，最多 10,000 条")
	}
	normalizeStyle(layout)
	if layout.TargetSize < 16 || layout.TargetSize > 200 || layout.SourceSize < 12 ||
		layout.SourceSize > 200 || layout.BottomAnchor < 50 || layout.BottomAnchor > 99 {
		return errors.New("字幕字号或底部锚点超出范围")
	}
	if len(layout.TargetFont) > 120 || len(layout.SourceFont) > 120 {
		return errors.New("字体名称过长")
	}
	if !isHexColor(layout.TargetColor) || !isHexColor(layout.SourceColor) {
		return errors.New("字幕颜色须为 #RRGGBB 格式")
	}
	if layout.Order != "zh-top" && layout.Order != "ja-top" {
		return errors.New("双语字幕顺序无效")
	}
	if layout.TargetWeight < 100 || layout.TargetWeight > 900 || layout.SourceWeight < 100 || layout.SourceWeight > 900 {
		return errors.New("字体粗细超出范围")
	}
	if layout.BoxOpacity < 0 || layout.BoxOpacity > 100 || layout.OutlineWidth < 0 || layout.OutlineWidth > 8 ||
		layout.SafeMarginPct < 1 || layout.SafeMarginPct > 25 {
		return errors.New("底框透明度、描边或安全边距超出范围")
	}
	seen := make(map[string]bool, len(cues))
	for index, item := range cues {
		if strings.TrimSpace(item.ID) == "" || len(item.ID) > 120 || seen[item.ID] {
			return fmt.Errorf("第 %d 条字幕的 ID 为空、过长或重复", index+1)
		}
		seen[item.ID] = true
		if item.SpeechStart < 0 || item.SpeechEnd <= item.SpeechStart ||
			item.DisplayStart < 0 || item.DisplayEnd <= item.DisplayStart ||
			item.DisplayEnd > 359999999 || item.SpeechEnd > 359999999 {
			return fmt.Errorf("第 %d 条字幕的起止时间无效", index+1)
		}
		if len(item.Source) > 12000 || len(item.Target) > 12000 || len(item.Speaker) > 120 {
			return fmt.Errorf("第 %d 条字幕的文本过长", index+1)
		}
		for _, state := range []string{item.Review.Source, item.Review.Translation, item.Review.Speaker} {
			if state != "pending" && state != "confirmed" && state != "stale" {
				return fmt.Errorf("第 %d 条字幕的审核状态无效", index+1)
			}
		}
	}
	seenSpeakers := make(map[string]bool, len(speakers))
	for index, sp := range speakers {
		if strings.TrimSpace(sp.ID) == "" || len(sp.ID) > 120 || seenSpeakers[sp.ID] {
			return fmt.Errorf("第 %d 个角色的 ID 为空、过长或重复", index+1)
		}
		seenSpeakers[sp.ID] = true
		if len(sp.ZhName) > 120 || len(sp.JaName) > 120 {
			return fmt.Errorf("第 %d 个角色的名称过长", index+1)
		}
		if sp.Color != "" && !isHexColor(sp.Color) {
			return fmt.Errorf("第 %d 个角色的颜色格式无效", index+1)
		}
		if sp.StyleOverride != nil {
			merged := mergeStyle(*layout, sp.StyleOverride)
			if err := validateStyleBounds(merged); err != nil {
				return fmt.Errorf("第 %d 个角色的自定义样式无效：%w", index+1, err)
			}
		}
	}
	for index, item := range cues {
		if item.StyleOverride != nil {
			merged := mergeStyle(*layout, item.StyleOverride)
			if err := validateStyleBounds(merged); err != nil {
				return fmt.Errorf("第 %d 条字幕的自定义样式无效：%w", index+1, err)
			}
		}
	}
	return nil
}

func validateStyleBounds(layout style) error {
	if layout.TargetSize < 16 || layout.TargetSize > 200 || layout.SourceSize < 12 ||
		layout.SourceSize > 200 || layout.BottomAnchor < 50 || layout.BottomAnchor > 99 {
		return errors.New("字幕字号或底部锚点超出范围")
	}
	if len(layout.TargetFont) > 120 || len(layout.SourceFont) > 120 {
		return errors.New("字体名称过长")
	}
	if !isHexColor(layout.TargetColor) || !isHexColor(layout.SourceColor) {
		return errors.New("字幕颜色须为 #RRGGBB 格式")
	}
	if layout.Order != "zh-top" && layout.Order != "ja-top" {
		return errors.New("双语字幕顺序无效")
	}
	if layout.TargetWeight < 100 || layout.TargetWeight > 900 || layout.SourceWeight < 100 || layout.SourceWeight > 900 {
		return errors.New("字体粗细超出范围")
	}
	if layout.BoxOpacity < 0 || layout.BoxOpacity > 100 || layout.OutlineWidth < 0 || layout.OutlineWidth > 8 ||
		layout.SafeMarginPct < 1 || layout.SafeMarginPct > 25 {
		return errors.New("底框透明度、描边或安全边距超出范围")
	}
	return nil
}
