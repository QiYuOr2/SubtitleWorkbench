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
	ID           string `json:"id"`
	SpeechStart  int64  `json:"speech_start_ms"`
	SpeechEnd    int64  `json:"speech_end_ms"`
	DisplayStart int64  `json:"display_start_ms"`
	DisplayEnd   int64  `json:"display_end_ms"`
	Source       string `json:"source_text"`
	Target       string `json:"target_text"`
	Speaker      string `json:"speaker"`
	Review       review `json:"review"`
}

type style struct {
	TargetSize   int `json:"target_size"`
	SourceSize   int `json:"source_size"`
	BottomAnchor int `json:"bottom_anchor"`
}

type project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Media    media  `json:"media"`
	Revision int    `json:"revision"`
	Cues     []cue  `json:"cues"`
	Style    style  `json:"style"`
}

type settings struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
}

type export struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Name     string `json:"name"`
	Created  string `json:"created_at"`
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
	`)
	if err != nil {
		db.Close()
		return store{}, err
	}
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
	return item, path, json.Unmarshal(data, &item)
}

func (s store) create(item project, path string) error {
	data, err := json.Marshal(item)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO projects VALUES (?, ?, ?, ?, ?, ?)",
		item.ID, item.Name, path, item.Revision, now(), data)
	return err
}

func (s store) update(item project) (bool, error) {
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
		return result, nil
	}
	if err != nil {
		return result, err
	}
	return result, json.Unmarshal(data, &result)
}

func (s store) setSettings(value settings) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("INSERT INTO settings VALUES (1, ?) ON CONFLICT(id) DO UPDATE SET document = excluded.document", data)
	return err
}

func (s store) saveExport(item project, output export) (bool, error) {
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

func validateEdit(cues []cue, layout style) error {
	if cues == nil || len(cues) > 10000 {
		return errors.New("字幕须为数组，最多 10,000 条")
	}
	if layout.TargetSize < 16 || layout.TargetSize > 200 || layout.SourceSize < 12 ||
		layout.SourceSize > 200 || layout.BottomAnchor < 50 || layout.BottomAnchor > 99 {
		return errors.New("字幕字号或底部锚点超出范围")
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
	return nil
}
