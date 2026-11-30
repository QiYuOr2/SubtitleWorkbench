package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestExportKeepsSavedRevision(t *testing.T) {
	storage, err := openStore(filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.db.Close() })
	const host, token = "127.0.0.1:8765", "test-session"
	handler := (api{store: storage, host: host, token: token}).routes(fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("workbench")},
	})

	request := func(method, path string, body any, expected int) *httptest.ResponseRecorder {
		t.Helper()
		var input io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			input = bytes.NewReader(data)
		}
		r := httptest.NewRequest(method, "http://"+host+path, input)
		r.Header.Set("X-Workbench-Session", token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, r)
		if response.Code != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, expected, response.Body)
		}
		return response
	}

	request(http.MethodGet, "/", nil, http.StatusOK)
	request(http.MethodGet, "/api/unknown", nil, http.StatusNotFound)
	item := project{ID: "project", Name: "示例", Revision: 1, Style: style{TargetSize: 52, SourceSize: 38, BottomAnchor: 92}, Cues: []cue{{
		ID: "cue", SpeechStart: 1004, SpeechEnd: 2005, DisplayStart: 1004, DisplayEnd: 2005,
		Source: "原文", Target: "译文", Review: review{Source: "confirmed", Translation: "confirmed", Speaker: "pending"},
	}}}
	if err := storage.create(item, "media.mp4"); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{"revision": 1}
	response := request(http.MethodPost, "/api/projects/project/exports", payload, http.StatusCreated)
	var output export
	if err := json.Unmarshal(response.Body.Bytes(), &output); err != nil {
		t.Fatal(err)
	}

	item.Cues[0].Source = "修改后的原文"
	edit := map[string]any{"revision": 1, "cues": item.Cues, "style": item.Style}
	response = request(http.MethodPut, "/api/projects/project", edit, http.StatusOK)
	var updated project
	if err := json.Unmarshal(response.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Revision != 2 || updated.Cues[0].Review.Translation != "stale" {
		t.Fatalf("unexpected saved revision: %+v", updated)
	}
	request(http.MethodPut, "/api/projects/project", edit, http.StatusConflict)
	request(http.MethodPost, "/api/projects/project/exports", payload, http.StatusConflict)
	response = request(http.MethodGet, "/api/exports/"+output.ID, nil, http.StatusOK)
	ass := response.Body.String()
	if !strings.Contains(ass, "0:00:01.00,0:00:02.01") ||
		!strings.Contains(ass, "译文\\N") || strings.Contains(ass, "修改后的原文") {
		t.Fatalf("unexpected snapshot: %s", ass)
	}
}

func TestCompileASSSortsAndAppliesBilingualStyle(t *testing.T) {
	item := project{
		ID:       "p1",
		Name:     "Bilingual",
		Revision: 1,
		Media:    media{Width: 1920, Height: 1080},
		Style: style{
			TargetFont:          "Noto Sans SC",
			TargetSize:          54,
			TargetColor:         "#FEF08A",
			SourceFont:          "Noto Sans JP",
			SourceSize:          34,
			SourceColor:         "#BAE6FD",
			Order:               "ja-top",
			BottomAnchor:        90,
			BoxOpacity:          70,
			OutlineWidth:        3,
			SafeMarginPct:       6,
			StripTrailingPeriod: true,
		},
		Cues: []cue{
			{ID: "late", SpeechStart: 5000, SpeechEnd: 6000, DisplayStart: 5000, DisplayEnd: 6000, Source: "二番目。", Target: "第二句。"},
			{ID: "early", SpeechStart: 1000, SpeechEnd: 2000, DisplayStart: 1000, DisplayEnd: 2000, Source: "一番目。", Target: "第一句。"},
		},
	}

	ass := compileASS(item)
	if !strings.Contains(ass, "Style: Target,Noto Sans SC,54,&H008AF0FE,") {
		t.Fatalf("missing expected Target style line: %s", ass)
	}
	earlyPos := strings.Index(ass, "一番目")
	latePos := strings.Index(ass, "二番目")
	if earlyPos < 0 || latePos < 0 || earlyPos > latePos {
		t.Fatalf("expected cues sorted by DisplayStart: %s", ass)
	}
	if strings.Contains(ass, "第一句。") || strings.Contains(ass, "一番目。") {
		t.Fatalf("expected trailing period stripped: %s", ass)
	}
	if !strings.Contains(ass, `{\fnNoto Sans JP\fs34\b400\c&H00FDE6BA\bord3}一番目\N{\fnNoto Sans SC\fs54\b600\c&H008AF0FE\bord3}第一句`) {
		t.Fatalf("expected ja-top order with independent font/size/color: %s", ass)
	}
}

func TestCompileASSBoxLayer(t *testing.T) {
	item := project{
		ID:       "p-box",
		Name:     "BoxTest",
		Revision: 1,
		Media:    media{Width: 1920, Height: 1080},
		Style: style{
			TargetSize: 52, SourceSize: 38, BottomAnchor: 92,
			ShowBox: true, BoxOpacity: 70, OutlineWidth: 2,
		},
		Cues: []cue{{ID: "c1", SpeechStart: 1000, SpeechEnd: 2000, DisplayStart: 1000, DisplayEnd: 2000, Source: "原文", Target: "译文"}},
	}
	withBox := compileASS(item)
	if !strings.Contains(withBox, "Dialogue: 0,0:00:01.00,0:00:02.00,Box,") || !strings.Contains(withBox, `\1a&H4C&\p1}m 0 0 l 1728 0`) {
		t.Fatalf("expected Box layer when ShowBox=true: %s", withBox)
	}
	item.Style.ShowBox = false
	withoutBox := compileASS(item)
	if strings.Contains(withoutBox, "Dialogue: 0,0:00:01.00,0:00:02.00,Box,") {
		t.Fatalf("expected no Box dialogue when ShowBox=false: %s", withoutBox)
	}
}
