package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestToday(t *testing.T) {
	path := filepath.Join(t.TempDir(), "art #1 海.db")
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	midnight := now.Add(-12 * time.Hour)
	if d, err := Today(path, now, Progress{}); err != nil || d != (Day{}) {
		t.Fatal(d, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("created history from menu")
	}
	s := openTest(t, path)
	add := func(key string, at time.Time, d time.Duration, finish bool) int64 {
		t.Helper()
		session, err := s.Begin(Project{Key: key, Name: key}, at)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save(session.ID, d, at.Add(d), finish); err != nil {
			t.Fatal(err)
		}
		return session.ID
	}
	add("yesterday", midnight.Add(-time.Hour), time.Minute, true)
	add("A", midnight.Add(-time.Minute), 90*time.Second, true)
	add("A", midnight.Add(time.Hour), time.Minute, true)
	add("empty", now, 0, true)
	id := add("B", now.Add(-2*time.Minute), time.Minute, false)
	for _, tc := range []struct{ live, want int }{{0, 150}, {30, 150}, {85, 175}} {
		d, err := Today(path, now, Progress{id, time.Duration(tc.live) * time.Second})
		if err != nil || d != (Day{time.Duration(tc.want) * time.Second, 3, 2}) {
			t.Fatal(d, err)
		}
	}
	// The menu must not finalize a running session.
	if err := s.Save(id, 90*time.Second, now.Add(-30*time.Second), true); err != nil {
		t.Fatal(err)
	}
}

func TestTodayAcrossLocalMidnightBeforeCheckpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s := openTest(t, path)
	now := time.Date(2026, 12, 17, 0, 0, 7, 0, time.UTC)
	session, err := s.Begin(Project{Key: "a", Name: "A"}, now.Add(-20*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	d, err := Today(path, now, Progress{session.ID, 19 * time.Second})
	if err != nil || d.Duration != 6*time.Second {
		t.Fatal(d, err)
	}
}
