package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

type logEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Scope   string `json:"scope"`
	Message string `json:"message"`
}

type appLogger struct {
	mu      sync.Mutex
	dir     string
	file    *os.File
	curDate string
	entries []logEntry
	maxMem  int
}

func newAppLogger(dataDir string) *appLogger {
	l := &appLogger{
		dir:    filepath.Join(dataDir, "logs"),
		maxMem: 500,
	}
	_ = os.MkdirAll(l.dir, 0700)
	l.rotateLocked(time.Now())
	l.pruneOldFilesLocked()
	return l
}

func (l *appLogger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

func (l *appLogger) rotateLocked(t time.Time) {
	day := t.Format("2006-01-02")
	if l.file != nil && l.curDate == day {
		return
	}
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	path := filepath.Join(l.dir, fmt.Sprintf("workbench-%s.log", day))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		l.file = f
		l.curDate = day
	}
}

func (l *appLogger) pruneOldFilesLocked() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "workbench-") && strings.HasSuffix(e.Name(), ".log") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	const keepDays = 7
	if len(names) > keepDays {
		for _, old := range names[:len(names)-keepDays] {
			_ = os.Remove(filepath.Join(l.dir, old))
		}
	}
}

func (l *appLogger) write(level, scope, format string, args ...any) {
	if l == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	nowTime := time.Now()
	entry := logEntry{
		Time:    nowTime.Format("2006-01-02 15:04:05.000"),
		Level:   level,
		Scope:   scope,
		Message: msg,
	}
	line := fmt.Sprintf("%s [%s] [%s] %s\n", entry.Time, entry.Level, entry.Scope, entry.Message)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.rotateLocked(nowTime)
	if l.file != nil {
		_, _ = l.file.WriteString(line)
	}
	_, _ = os.Stderr.WriteString(line)
	l.entries = append(l.entries, entry)
	if len(l.entries) > l.maxMem {
		l.entries = l.entries[len(l.entries)-l.maxMem:]
	}
}

func (l *appLogger) Info(scope, format string, args ...any) {
	l.write("INFO", scope, format, args...)
}

func (l *appLogger) Warn(scope, format string, args ...any) {
	l.write("WARN", scope, format, args...)
}

func (l *appLogger) Error(scope, format string, args ...any) {
	l.write("ERROR", scope, format, args...)
}

func (l *appLogger) snapshot(limit int) (string, string, []logEntry) {
	if l == nil {
		return "", "", []logEntry{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if limit <= 0 || limit > len(l.entries) {
		limit = len(l.entries)
	}
	start := len(l.entries) - limit
	out := make([]logEntry, limit)
	copy(out, l.entries[start:])
	curFile := ""
	if l.curDate != "" {
		curFile = filepath.Join(l.dir, fmt.Sprintf("workbench-%s.log", l.curDate))
	}
	return l.dir, curFile, out
}

func (l *appLogger) currentFilePath() string {
	if l == nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.curDate == "" {
		return ""
	}
	return filepath.Join(l.dir, fmt.Sprintf("workbench-%s.log", l.curDate))
}
