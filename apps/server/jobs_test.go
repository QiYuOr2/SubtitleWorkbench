package main

import (
	"path/filepath"
	"testing"
)

func TestParseASRSegmentsAndPreserveLockedCues(t *testing.T) {
	raw := []byte(`{
		"segments": [
			{"start": 1.25, "end": 2.80, "text": "お弁当？"},
			{"start": 3.00, "end": 5.50, "text": "うん、イギリスでは……"}
		]
	}`)
	generated, err := parseASRSegments(raw, 10000)
	if err != nil {
		t.Fatalf("parseASRSegments failed: %v", err)
	}
	if len(generated) != 2 {
		t.Fatalf("want 2 segments, got %d", len(generated))
	}
	if generated[0].SpeechStart != 1250 || generated[0].SpeechEnd != 2800 || generated[0].Review.Source != "pending" {
		t.Fatalf("unexpected first cue: %+v", generated[0])
	}

	existing := []cue{
		{ID: "locked-1", SpeechStart: 500, SpeechEnd: 1000, DisplayStart: 500, DisplayEnd: 1000, Source: "手工锁定", Locked: true},
		{ID: "unlocked-1", SpeechStart: 1200, SpeechEnd: 2000, DisplayStart: 1200, DisplayEnd: 2000, Source: "旧识别", Locked: false},
	}
	merged := mergeTranscribedCues(existing, generated)
	if len(merged) != 3 {
		t.Fatalf("want 3 merged cues (1 locked + 2 generated), got %d", len(merged))
	}
	if merged[0].ID != "locked-1" || !merged[0].Locked {
		t.Fatalf("expected locked cue preserved first: %+v", merged[0])
	}
}

func TestOpenStoreMarksStaleRunningJobsInterrupted(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "app.sqlite")
	storage, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	item := project{ID: "p1", Name: "Test", Revision: 1, Style: defaultStyle(1080), Cues: []cue{}}
	if err := storage.create(item, "a.mp4"); err != nil {
		t.Fatal(err)
	}
	ts := now()
	if err := storage.createJob(job{
		ID: "j1", ProjectID: "p1", Kind: "transcribe", Status: "running", Stage: "transcribe",
		Message: "running", CreatedAt: ts, UpdatedAt: ts,
	}); err != nil {
		t.Fatal(err)
	}
	storage.db.Close()

	reopened, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	got, err := reopened.getJob("j1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "interrupted" {
		t.Fatalf("want interrupted after restart, got %s", got.Status)
	}
}
