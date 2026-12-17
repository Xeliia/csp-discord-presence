package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestPreviewSkipsLocalHistory(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	opts := options{preview: true, idleThreshold: time.Minute, duration: time.Millisecond}
	opts.Tracking.Enabled = true
	opts.General.Tray = true
	var logs bytes.Buffer
	if err := runSingleton(slog.New(slog.NewTextHandler(&logs, nil)), opts, `Local\CSPPresenceTestPreview`); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("tray=false")) || bytes.Contains(logs.Bytes(), []byte("tray unavailable")) {
		t.Fatal("preview should stay in the console", logs.String())
	}
	path := filepath.Join(base, "CSPPresence", "history.db")
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("preview should not prepare history", err)
	}
	store, err := openHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("dormant watcher created history", err)
	}
}

func TestDuplicateLaunch(t *testing.T) {
	name, err := windows.UTF16PtrFromString(`Local\CSPPresenceSingleton`)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateMutex(nil, false, name)
	if h != 0 {
		defer windows.CloseHandle(h)
	}
	if err != nil && err != windows.ERROR_ALREADY_EXISTS {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	if err := run(slog.New(slog.NewTextHandler(&logs, nil)), options{duration: time.Second}); err != nil {
		t.Fatalf("duplicate launch: %v", err)
	}
	if !bytes.Contains(logs.Bytes(), []byte("already running")) {
		t.Fatal(logs.String())
	}
}
