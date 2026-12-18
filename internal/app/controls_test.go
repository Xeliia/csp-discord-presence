package app

import (
	"context"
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

func TestDockedPresenceWithoutProjectName(t *testing.T) {
	const suffix = "(3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO"
	w := monitor.Window{PID: 8, HWND: 42, ClassName: "742DEA58-ED6B-4402-BC11-20DFC6D08040", Title: "CLIP STUDIO PAINT", Foreground: true}
	snap := monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}}
	sampler := Sampler{
		Windows: func() (monitor.Snapshot, error) { return snap, nil },
		Idle:    func() (time.Duration, error) { return 0, nil },
		Documents: document.Resolver{Detector: document.WindowDetector{ReadTitle: func(monitor.Window) string {
			return "Private " + suffix + "\n" + suffix
		}}},
	}
	p := new(fakePresence)
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Controls: NewControls(true, true),
		Observe: sampler.Observe, Tracker: &tracker.Tracker{},
		Presenter: discord.Presenter{ShowName: true, ShowProjectTime: true},
		Publish:   func(a discord.Activity) (Presence, error) { return p, p.Update(a) },
	}
	start := time.Now()
	pollAt(&r, start)
	if len(p.updates) != 0 || r.state != monitor.StateUnknown {
		t.Fatal("published before confirming the canvas")
	}
	pollAt(&r, start.Add(2*time.Second))
	pollAt(&r, start.Add(4*time.Second))
	if len(p.updates) != 1 || p.updates[0] != (discord.Activity{Details: "Currently Drawing", Start: start.Unix() + 2}) {
		t.Fatal("wrong first activity", p.updates)
	}
	if s := r.Controls.Snapshot(); !s.CanvasOnly || s.DrawingElapsed != 2*time.Second || s.Progress.ID != 0 {
		t.Fatal("incorrect anonymous timer or project", s)
	}
	snap.Focus, snap.Windows[0].Foreground = monitor.FocusOther, false
	pollAt(&r, start.Add(18*time.Second))
	if len(p.updates) != 2 || p.updates[1] != (discord.Activity{Details: "Canvas open", State: "In background"}) {
		t.Fatal("expected background without clock or name", p.updates)
	}
}

func TestHideAndPause(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	store, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	c := NewControls(true, true)
	var starts []int64
	var reads, checks int
	p := new(fakePresence)
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Controls: c, Tracker: &tracker.Tracker{History: store},
		Observe:     func() (Sample, error) { reads++; return sample(true, document.Result{Name: "Sketch"}), nil },
		WhilePaused: func() (bool, error) { checks++; return true, nil },
		Publish:     func(a discord.Activity) (Presence, error) { starts = append(starts, a.Start); return p, nil },
	}
	start := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	tick := func(seconds int) time.Time {
		now := start.Add(time.Duration(seconds) * time.Second)
		pollAt(&r, now)
		return now
	}
	tick(0)
	c.TogglePrivacy()
	tick(2)
	tick(4)
	if s := c.Snapshot(); s.Connected || !s.Hidden || s.DrawingElapsed != 4*time.Second || s.ProjectTotal != 4*time.Second || s.Progress.Elapsed != 4*time.Second || p.clears != 1 || len(starts) != 1 {
		t.Fatal("hiding must clear promptly and keep tracking", s)
	}
	c.TogglePrivacy()
	now := tick(6)
	if len(starts) != 2 || starts[1] != now.Unix() || c.Snapshot().Progress.Elapsed != 6*time.Second {
		t.Fatal("fresh public timer, continuous local time", starts, c.Snapshot())
	}
	c.TogglePrivacy()
	c.TogglePause()
	tick(7)
	tick(8)
	if s := c.Snapshot(); s.Progress.ID != 0 || !s.Paused || !s.Hidden || p.clears != 2 || reads != 4 || checks != 2 {
		t.Fatal("pause did not bypass readings and close history", s, reads, checks)
	}
	c.TogglePause()
	tick(9)
	if s := c.Snapshot(); s.Connected || s.Paused || !s.Hidden || s.State != monitor.StateDrawing || len(starts) != 2 {
		t.Fatal("resume must respect existing privacy", s)
	}
	c.TogglePrivacy()
	now = tick(11)
	d, err := storage.Today(path, now, c.Snapshot().Progress)
	if err != nil || d != (storage.Day{Duration: 8 * time.Second, Sessions: 2, Projects: 1}) || len(starts) != 3 {
		t.Fatal("pause gap credited", d, err)
	}
	r.stopTracking()
	r.clear()
}

func TestControlsWakePausedExitOnClose(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c := NewControls(true, false)
	sampled := make(chan struct{}, 1)
	done := make(chan struct{})
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Controls: c, ExitOnClose: true,
		PollInterval: time.Hour, DormantInterval: time.Hour,
		Observe:     func() (Sample, error) { return sample(true, document.Result{Name: "Test"}), nil },
		Publish:     func(discord.Activity) (Presence, error) { sampled <- struct{}{}; return new(fakePresence), nil },
		WhilePaused: func() (bool, error) { return false, nil },
	}
	go func() { defer close(done); r.Run(ctx) }()
	select {
	case <-sampled:
		c.TogglePause()
	case <-ctx.Done():
		t.Fatal("watcher failed to start")
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("pause did not wake the watcher")
	}
	if s := c.Snapshot(); !s.Paused || s.Connected || s.State != monitor.StateCSPClosed {
		t.Fatal(s)
	}
}

type failedClear struct{ fakePresence }

func (*failedClear) Close() error { return errors.New("no acknowledgement") }

func TestPauseDuringObservation(t *testing.T) {
	c := NewControls(true, true)
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Controls: c, current: new(failedClear),
		Observe:     func() (Sample, error) { c.TogglePause(); return sample(true, document.Result{Name: "Sketch"}), nil },
		WhilePaused: func() (bool, error) { return true, nil },
		Publish:     func(discord.Activity) (Presence, error) { t.Fatal("published after pause"); return nil, nil },
	}
	pollAt(&r, time.Now())
	if s := c.Snapshot(); s.Connected || !s.ClearFailed || !s.TrackingUnavailable || s.State != monitor.StateUnknown || r.canvas.name != "" {
		t.Fatal("stale observation or inaccurate status", s)
	}
}

func TestExitDuringObservation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := Runner{
		Log: slog.New(slog.DiscardHandler), Controls: NewControls(true, false),
		Observe: func() (Sample, error) {
			cancel()
			return sample(true, document.Result{Name: "Sketch"}), nil
		},
		Publish: func(discord.Activity) (Presence, error) { t.Fatal("published after exit"); return nil, nil },
	}
	r.Run(ctx)
}

func TestPreviewControls(t *testing.T) {
	c := NewControls(true, false)
	if s := c.Snapshot(); s.PreviewConfigured || s.PreviewEnabled {
		t.Fatalf("expected preview unconfigured and disabled by default, got %+v", s)
	}
	// Cannot enable before configured.
	c.SetPreviewEnabled(true)
	if c.Snapshot().PreviewEnabled {
		t.Fatal("preview should stay disabled when unconfigured")
	}
	if c.TogglePreview() {
		t.Fatal("TogglePreview should return false when unconfigured")
	}

	c.SetPreviewConfigured(true)
	if !c.TogglePreview() || !c.Snapshot().PreviewEnabled {
		t.Fatal("expected TogglePreview to enable preview once configured")
	}
	c.SetPreviewConfigured(false)
	if s := c.Snapshot(); s.PreviewConfigured || s.PreviewEnabled {
		t.Fatalf("forgetting credentials must also disable preview, got %+v", s)
	}

	// Discord disabled blocks preview enabling.
	noDiscord := NewControls(false, false)
	noDiscord.SetPreviewConfigured(true)
	noDiscord.SetPreviewEnabled(true)
	if noDiscord.Snapshot().PreviewEnabled {
		t.Fatal("preview must stay disabled when Discord is disabled")
	}
}

type fakePreviewProvider struct {
	clearCalls int
	url        string
}

func (f *fakePreviewProvider) ActiveURL() string {
	return f.url
}

func (f *fakePreviewProvider) Clear(_ context.Context) error {
	f.clearCalls++
	f.url = ""
	return nil
}

func TestRunnerCanvasPreviewLifecycle(t *testing.T) {
	c := NewControls(true, false)
	c.SetPreviewConfigured(true)

	p := new(fakePresence)
	const previewURL = "https://example.supabase.co/storage/v1/object/public/csp-previews/abc.png"
	fp := &fakePreviewProvider{url: previewURL}
	obs := Sample{
		Observation: monitor.Observation{CSPRunning: true, CSPForeground: true, HasActiveDocument: true},
		Canvas:      document.Selection{Result: document.Result{Name: "Poster", Source: "caption"}, PID: 7, HWND: 99},
	}

	r := Runner{
		Log:           slog.New(slog.DiscardHandler),
		Controls:      c,
		CanvasPreview: fp,
		Presenter:     discord.Presenter{Logo: "csp_logo"},
		Observe:       func() (Sample, error) { return obs, nil },
		Publish:       func(a discord.Activity) (Presence, error) { return p, p.Update(a) },
	}

	start := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	pollAt(&r, start)
	if len(p.updates) != 1 || p.updates[0].Image != previewURL || p.updates[0].SmallImage != "csp_logo" || p.updates[0].SmallText != "Clip Studio Paint" || !c.Snapshot().PreviewEnabled {
		t.Fatalf("expected active preview URL + CSP logo badge in Discord Image, got updates=%+v status=%+v", p.updates, c.Snapshot())
	}

	// Switching to background keeps the manual preview active; unconfirmed polls
	// revert to Switching Canvases + normal CSP logo without deleting Supabase object.
	obs.Observation.CSPForeground = false
	pollAt(&r, start.Add(16*time.Second))
	if len(p.updates) != 2 || p.updates[1].Image != previewURL {
		t.Fatalf("expected preview URL preserved in background, got %+v", p.updates)
	}
	obs.Observation = monitor.Observation{CSPRunning: true, CSPForeground: true, Inconclusive: true}
	obs.Canvas = document.Selection{}
	pollAt(&r, start.Add(32*time.Second))
	if len(p.updates) != 3 || p.updates[2].Details != "Switching Canvases" || p.updates[2].Image != "csp_logo" || p.updates[2].SmallImage != "" || fp.clearCalls != 0 {
		t.Fatalf("expected Switching Canvases with plain csp_logo and clears=0 during unconfirmed poll, clears=%d updates=%+v", fp.clearCalls, p.updates)
	}

	// Removing manual preview reverts Image to Logo and clears SmallImage badge.
	fp.url = ""
	obs.Observation = monitor.Observation{CSPRunning: true, CSPForeground: true, HasActiveDocument: true}
	obs.Canvas = document.Selection{Result: document.Result{Name: "Poster", Source: "caption"}, PID: 7, HWND: 99}
	pollAt(&r, start.Add(48*time.Second))
	if len(p.updates) != 4 || p.updates[3].Image != "csp_logo" || p.updates[3].SmallImage != "" || p.updates[3].SmallText != "" || c.Snapshot().PreviewEnabled {
		t.Fatalf("expected logo revert without small badge after manual remove, updates=%+v status=%+v", p.updates, c.Snapshot())
	}

	// Re-upload then Paint exits -> clears preview.
	fp.url = previewURL
	pollAt(&r, start.Add(64*time.Second))
	obs.Observation = monitor.Observation{CSPRunning: false}
	obs.Canvas = document.Selection{}
	pollAt(&r, start.Add(80*time.Second))
	if fp.clearCalls == 0 || fp.url != "" || c.Snapshot().PreviewEnabled {
		t.Fatalf("expected preview clear on Paint exit, clears=%d url=%q", fp.clearCalls, fp.url)
	}
}
