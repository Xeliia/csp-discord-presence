package app

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
	"github.com/Xeliia/csp-discord-presence/internal/tracker"
)

func TestProjectTotalAcrossDaysAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	zone := time.FixedZone("UTC+8", 8*60*60)
	first := time.Date(2026, 12, 17, 23, 58, 0, 0, zone)
	s := sample(true, document.Result{Name: "Study"})
	for day := 0; day < 2; day++ {
		store, err := storage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		c := NewControls(true, true)
		p := new(fakePresence)
		r := Runner{
			Log: slog.New(slog.DiscardHandler), Controls: c, Observe: func() (Sample, error) { return s, nil },
			Tracker:   &tracker.Tracker{History: store, Identity: tracker.Identity{PrivateKey: make([]byte, 32)}},
			Presenter: discord.Presenter{ShowProjectTime: true},
			Publish:   func(a discord.Activity) (Presence, error) { return p, p.Update(a) },
		}
		start := first.Add(time.Duration(day) * 5 * time.Minute)
		end := start.Add(70 * time.Second)
		for now := start; !now.After(end); now = now.Add(2 * time.Second) {
			pollAt(&r, now)
		}
		got := c.Snapshot()
		want := time.Duration(day+1) * 70 * time.Second
		if !got.ProjectTracked || got.DrawingElapsed != 70*time.Second || got.ProjectTotal != want {
			t.Fatal("tray", day, got)
		}
		today, err := storage.Today(path, end, got.Progress)
		if err != nil || today.Duration != 70*time.Second || today.Sessions != 1 {
			t.Fatal("today", today, err)
		}
		if len(p.updates) == 0 || p.updates[0].State != []string{"Tracked: <1m", "Tracked: 1m"}[day] || p.updates[0].Start != start.Unix() {
			t.Fatal("first public card", day, p.updates)
		}
		s.Observation.CSPForeground = false
		pollAt(&r, end.Add(2*time.Second))
		if bg := c.Snapshot(); bg.ProjectTotal != want || bg.DrawingElapsed != 70*time.Second || bg.Progress.ID != 0 {
			t.Fatal("lost total on focus change", bg)
		}
		s.Observation.CSPForeground = true
		if day == 1 {
			s.Canvas.Name = "Another drawing"
			pollAt(&r, end.Add(4*time.Second))
			if other := c.Snapshot(); !other.ProjectTracked || other.ProjectTotal != 0 || other.DrawingElapsed != 0 {
				t.Fatal("stale project", other)
			}
			s.Canvas.Name = "Illustration"
			pollAt(&r, end.Add(6*time.Second))
			if excluded := c.Snapshot(); excluded.ProjectTracked {
				t.Fatal("untracked project has a total", excluded)
			}
		}
		r.stopTracking()
		r.clear()
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPublicDrawingWithPrivateHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	w := monitor.Window{PID: 8, HWND: 42, ClassName: "742DEA58-ED6B-4402-BC11-20DFC6D08040", Title: "CLIP STUDIO PAINT", Foreground: true}
	const name = "Study-final(01-02-03)"
	const metadata = " (3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO"
	title := name + "*" + metadata
	sampler := Sampler{
		Windows: func() (monitor.Snapshot, error) {
			return monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}}, nil
		},
		Idle:      func() (time.Duration, error) { return 0, nil },
		Documents: document.Resolver{Detector: document.WindowDetector{ReadTitle: func(monitor.Window) string { return title + "\n" + title }}},
	}
	tr := &tracker.Tracker{History: store, Identity: tracker.Identity{PrivateKey: make([]byte, 32)}}
	start := time.Unix(10000, 0)
	// Seed one earlier private session, then draw on the same docked canvas.
	for _, d := range []time.Duration{-2 * time.Hour, -time.Hour - 30*time.Minute} {
		if _, err := tr.Record(start.Add(d), document.Result{Name: name}, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := tr.Stop(); err != nil {
		t.Fatal(err)
	}
	p := new(fakePresence)
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Observe: sampler.Observe, Tracker: tr,
		Controls:  NewControls(true, true),
		Presenter: discord.Presenter{ShowName: true, ShowDockedDimensions: true, ShowProjectTime: true},
		Publish:   func(a discord.Activity) (Presence, error) { return p, p.Update(a) },
	}
	pollAt(&r, start)
	pollAt(&r, start.Add(2*time.Second))
	// Saving the edited canvas must preserve both timers and the project key.
	title = name + metadata
	pollAt(&r, start.Add(4*time.Second))
	if got := r.Controls.Snapshot(); !got.ProjectTracked || got.DrawingElapsed != 2*time.Second || got.ProjectTotal != 30*time.Minute+2*time.Second {
		t.Fatal("tray after save", got)
	}
	want := discord.Activity{Details: "Drawing: " + name, State: "3500 × 4500 px · Tracked: 30m", Start: start.Unix() + 2}
	if len(p.updates) != 1 || p.updates[0] != want {
		t.Fatal(p.updates)
	}
	r.Presenter.HideDimensions = true
	s, err := sampler.Observe()
	if err != nil || r.Presenter.Activity(monitor.StateDrawing, s.Canvas.Result, start, new(30*time.Minute)).State != "Tracked: 30m" {
		t.Fatal("global dimension opt-out must override docked dimensions")
	}
	// Selecting the Information row replaces only the public time. A minute
	// change and a lost label must preserve the same private drawing session.
	r.Presenter.HideDimensions = false
	value := document.WorkTime{Enabled: true, Known: true, Minutes: 28*60 + 10}
	sampler.WorkTime = func(monitor.Window) document.WorkTime { return value }
	for i, line := range []string{"3500 × 4500 px · Work time: 28h 10m", "3500 × 4500 px · Work time: 28h 11m", "3500 × 4500 px"} {
		if i == 1 {
			value.Minutes++
		}
		if i == 2 {
			value.Known = false
		}
		for sec := 6 + i*16; sec <= 20+i*16; sec += 2 {
			pollAt(&r, start.Add(time.Duration(sec)*time.Second))
		}
		want.State = line
		if len(p.updates) != i+2 || p.updates[i+1] != want {
			t.Fatal("unexpected card", p.updates)
		}
		got := r.Controls.Snapshot()
		elapsed := time.Duration(18+16*i) * time.Second
		if got.WorkTime != value || got.DrawingElapsed != elapsed || got.ProjectTotal != 30*time.Minute+elapsed {
			t.Fatal("incorrect timing", got)
		}
	}
	r.stopTracking()
	r.clear()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	err = db.QueryRow("SELECT COUNT(*) FROM projects WHERE document_key LIKE 'private:%' AND document_name LIKE 'Private %' AND canvas_width IS NULL AND canvas_height IS NULL AND total_active_seconds=1850").Scan(&count)
	if err != nil || count != 1 {
		t.Fatal("project history must remain pseudonymous", count, err)
	}
}

func TestOptionalTimePolicies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := sample(true, document.Result{Name: "Sketch"})
	r := Runner{
		Log:       slog.New(slog.DiscardHandler),
		Observe:   func() (Sample, error) { return s, nil },
		Tracker:   &tracker.Tracker{History: store, CheckpointInterval: 2 * time.Second},
		CountIdle: true, CountBackground: true,
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 3; i++ {
		s.Observation.CSPForeground = i != 2
		if i > 0 {
			s.Observation.IdleDuration = DefaultIdleThreshold
		}
		start := time.Unix(int64(100+i*4), 0)
		pollAt(&r, start)
		pollAt(&r, start.Add(2*time.Second))
		if r.drawingSince.IsZero() != (i > 0) {
			t.Fatal("incorrect session timer", i)
		}
		var periods, total int
		err = db.QueryRow("SELECT COUNT(*),SUM(active_seconds) FROM sessions").Scan(&periods, &total)
		if err != nil || periods != i+1 || total != 2*(i+1) {
			t.Fatal(periods, total, err)
		}
	}
	r.stopTracking()
}

func TestLockedCheckpointAcrossSwitchAndExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := sample(true, document.Result{Name: "Art"})
	closed := 0
	r := Runner{Log: slog.New(slog.DiscardHandler), Observe: func() (Sample, error) { return s, nil },
		Tracker:       &tracker.Tracker{History: store, CheckpointInterval: 2 * time.Second},
		OnPaintClosed: func() error { closed++; return store.Close() }}
	tick := func(sec int64) { pollAt(&r, time.Unix(sec, 0)) }
	tick(100)
	tick(102)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE projects SET document_name=document_name"); err != nil {
		t.Fatal(err)
	}
	tick(104)
	if r.historyBackoff != 2*time.Second || r.Tracker == nil {
		t.Fatal("no retry", r.historyBackoff)
	}
	s.Canvas.Name = "Next"
	tick(106)
	if r.historyBackoff != 4*time.Second {
		t.Fatal(r.historyBackoff)
	}
	s = Sample{}
	tick(108)
	if closed != 0 {
		t.Fatal("released pending save")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tick(110)
	if closed != 1 || !r.historyRetryAt.IsZero() {
		t.Fatal(closed, r.historyRetryAt)
	}
	s = sample(true, document.Result{Name: "Next"})
	tick(112)
	tick(114)
	s = Sample{}
	tick(116)
	for name, want := range map[string]int{"Art": 4, "Next": 2} {
		var total int
		err := db.QueryRow("SELECT total_active_seconds FROM projects WHERE document_name=?", name).Scan(&total)
		if err != nil || total != want {
			t.Fatal(name, total, err)
		}
	}
}

func TestHistoryWithoutDiscord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a := sample(true, document.Result{Name: "Art"})
	b := sample(true, document.Result{Name: "Poster"})
	var current Sample
	var failure error
	closed := 0
	r := Runner{
		OnPaintClosed: func() error { closed++; return store.Close() },
		Log:           slog.New(slog.DiscardHandler),
		Observe:       func() (Sample, error) { return current, failure },
		Tracker:       &tracker.Tracker{History: store},
		Presenter:     discord.Presenter{Project: "Alias"},
		Publish:       func(discord.Activity) (Presence, error) { return nil, errors.New("Discord offline") },
	}
	tick := func(sec int64, s Sample) {
		current = s
		pollAt(&r, time.Unix(sec, 0))
	}
	idle := a
	idle.Observation.IdleDuration = DefaultIdleThreshold
	bg := a
	bg.Observation.CSPForeground = false
	tick(100, a)
	tick(102, a)
	tick(104, idle)
	tick(106, a)
	tick(108, a)
	tick(110, bg)
	tick(112, a)
	tick(114, a)
	tick(116, b)
	tick(118, b)
	tick(900, b) // resume after sleep
	tick(902, b)
	failure = errors.New("snapshot failed")
	tick(904, b)
	failure = nil
	tick(906, b)
	tick(908, b)
	tick(910, sample(false, document.Result{}))
	tick(911, sample(false, document.Result{}))
	if closed != 1 {
		t.Fatal("history close count", closed)
	}
	a.Canvas.Name = "ART"
	tick(912, a)
	tick(914, a)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.Run(ctx) // flush an active session on shutdown

	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projects, open int
	err = db.QueryRow("SELECT COUNT(*), (SELECT COUNT(*) FROM sessions WHERE ended_at IS NULL) FROM projects").Scan(&projects, &open)
	if err != nil || projects != 2 || open != 0 {
		t.Fatal(projects, open, err)
	}
	for key, want := range map[string]int{"name:art": 8, "name:poster": 6} {
		var total int
		err = db.QueryRow("SELECT total_active_seconds FROM projects WHERE document_key=?", key).Scan(&total)
		if err != nil || total != want {
			t.Fatal(key, total, err)
		}
	}

	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	r = Runner{
		Log:       slog.New(slog.DiscardHandler),
		Observe:   func() (Sample, error) { return a, nil },
		Tracker:   &tracker.Tracker{History: reopened},
		Presenter: discord.Presenter{ShowProjectTime: true},
		Publish: func(got discord.Activity) (Presence, error) {
			if got.State != "Tracked: <1m" || got.Start != 2000 || got.Details != "Currently Drawing" {
				t.Fatal(got)
			}
			return new(fakePresence), nil
		},
	}
	tick(2000, a)
	if r.current == nil {
		t.Fatal("no publication")
	}
	r.stopTracking()
	r.clear()
}
