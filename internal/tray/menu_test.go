package tray

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

func TestCanvasOnlyTimer(t *testing.T) {
	s := app.Status{State: monitor.StateDrawing, CanvasOnly: true, Tracking: true, DrawingElapsed: 65 * time.Second}
	items := menu(s, storage.Day{}, nil)
	if !slices.Contains(items, item{label: "This session  ·  1m 05s"}) || !slices.Contains(items, item{label: "Name unreadable · project time not saved"}) {
		t.Fatal(items)
	}
}

func TestSeparateDrawingTimes(t *testing.T) {
	s := app.Status{State: monitor.StateDrawing, Tracking: true, ProjectTracked: true, DrawingElapsed: 2 * time.Minute, ProjectTotal: 3*time.Hour + 2*time.Minute,
		WorkTime: document.WorkTime{Enabled: true, Known: true, Minutes: 1691}}
	for _, hidden := range []bool{false, true} {
		s.Hidden = hidden
		items := menu(s, storage.Day{Duration: time.Hour}, nil)
		for _, label := range []string{"This session  ·  2m 00s", "Paint Work time  ·  28h 11m", "Tracked here  ·  3h 02m 00s", "Today  ·  1h 00m 00s"} {
			if !slices.Contains(items, item{label: label}) {
				t.Fatal("missing", label, items)
			}
		}
	}
	s.State = monitor.StateBackground
	if items := menu(s, storage.Day{}, nil); !slices.Contains(items, item{label: "Last session  ·  2m 00s"}) || !slices.Contains(items, item{label: "Tracked here  ·  3h 02m 00s"}) {
		t.Fatal(items)
	}
	s.Paused = true
	for _, entry := range menu(s, storage.Day{}, nil) {
		if strings.Contains(entry.label, "Tracked here") || strings.Contains(entry.label, "Last session") {
			t.Fatal("stale project", entry)
		}
	}
}

func TestMenuStatus(t *testing.T) {
	d := storage.Day{Duration: time.Hour + time.Second + time.Millisecond, Projects: 1, Sessions: 3}
	s := app.Status{Tracking: true, Discord: true, Hidden: true, Paused: true, State: monitor.StateDrawing}
	entries := menu(s, d, nil)
	for _, want := range []item{
		{label: "CSP Presence  ·  Paused"}, {label: "Discord hidden"},
		{label: "Today  ·  1h 00m 01s"}, {label: "1 project  ·  3 sessions"},
		{label: "Hide Discord activity", command: privacy, checked: true},
		{label: "Resume watcher", command: pause}, {label: "Exit CSP Presence", command: quit},
	} {
		if !slices.Contains(entries, want) {
			t.Errorf("missing %+v in %+v", want, entries)
		}
	}
	for _, entry := range menu(app.Status{}, d, nil) {
		if entry.command == privacy || strings.Contains(entry.label, "Today") {
			t.Error("disabled feature", entry)
		}
	}
	s.Retrying = true
	s.ClearFailed = true
	entries = menu(s, d, errors.New("sensitive name"))
	for _, want := range []string{"Discord clear unconfirmed", "Today's history unavailable", "History paused · retrying"} {
		if !slices.Contains(entries, item{label: want}) {
			t.Error("missing warning", want)
		}
	}
	for _, entry := range entries {
		if strings.Contains(entry.label, "sensitive") {
			t.Fatal("raw error exposed")
		}
	}
}
