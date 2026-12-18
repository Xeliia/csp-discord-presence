package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

func pollAt(r *Runner, now time.Time) time.Duration {
	return r.poll(context.Background(), func() time.Time { return now })
}

func sample(running bool, doc document.Result) Sample {
	return Sample{
		Observation: monitor.Observation{
			CSPRunning:        running,
			CSPForeground:     running,
			HasActiveDocument: doc.Name != "",
			Inconclusive:      doc.Name == "" && !doc.Workspace,
		},
		Canvas: document.Selection{Result: doc},
	}
}

type fakePresence struct {
	err       error
	clears    int
	updates   []discord.Activity
	updateErr error
}

func (p *fakePresence) Update(a discord.Activity) error {
	p.updates = append(p.updates, a)
	return p.updateErr
}
func (p *fakePresence) Poll() error  { return p.err }
func (p *fakePresence) Close() error { p.clears++; return nil }

func TestMainMenuLifecycle(t *testing.T) {
	for _, oneShot := range []bool{false, true} {
		menu := Sample{Observation: monitor.Observation{MainMenu: true, Inconclusive: true}}
		s := menu
		closed := 0
		var cards []discord.Activity
		p := new(fakePresence)
		r := Runner{
			Log: slog.New(slog.DiscardHandler), ExitOnClose: oneShot,
			Observe:       func() (Sample, error) { return s, nil },
			Publish:       func(a discord.Activity) (Presence, error) { cards = append(cards, a); return p, nil },
			OnPaintClosed: func() error { closed++; return nil },
			Presenter:     discord.Presenter{Project: "Alias", ShowProjectTime: true, Workspace: "home"},
		}
		now := time.Now()
		pollAt(&r, now)
		want := discord.Activity{Details: "In Main Menu", State: "Picking or creating a canvas", Image: "home"}
		if len(cards) != 1 || cards[0] != want || r.seenPaint || !r.drawingSince.IsZero() {
			t.Fatal(cards)
		}
		s = sample(true, document.Result{Name: "Study"})
		pollAt(&r, now.Add(16*time.Second))
		if len(p.updates) != 1 || p.updates[0].Start == 0 || !r.seenPaint {
			t.Fatal("no drawing timer", p.updates)
		}
		s = menu
		pollAt(&r, now.Add(18*time.Second))
		if closed != 1 || p.clears != 1 || !r.drawingSince.IsZero() {
			t.Fatal("Paint exit did not end drawing")
		}
		if oneShot {
			if r.state != monitor.StateCSPClosed || len(cards) != 1 {
				t.Fatal("one-shot mode remained in menu")
			}
		} else if r.state != monitor.StateMainMenu || len(cards) != 2 || cards[1] != want {
			t.Fatal(cards)
		}
		s = Sample{}
		pollAt(&r, now.Add(20*time.Second))
		if closed != 1 || r.current != nil || r.state != monitor.StateCSPClosed {
			t.Fatal("did not return to standby")
		}
	}
}

func TestPaintLifecycle(t *testing.T) {
	var running bool
	var probeErr error
	var sessions []*fakePresence
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (Sample, error) { return sample(running, document.Result{}), probeErr },
		Publish: func(discord.Activity) (Presence, error) {
			p := new(fakePresence)
			sessions = append(sessions, p)
			return p, nil
		},
	}
	now := time.Now()
	if pollAt(&r, now) != dormantInterval || len(sessions) != 0 {
		t.Fatal("published without Paint")
	}
	running = true
	if pollAt(&r, now) != activeInterval {
		t.Fatal("expected active polling")
	}
	pollAt(&r, now)
	if len(sessions) != 1 {
		t.Fatal("expected one publish while running")
	}
	running = false
	probeErr = errors.New("snapshot failed")
	pollAt(&r, now)
	if sessions[0].clears != 0 {
		t.Fatal("snapshot error cleared presence")
	}
	running, probeErr = true, nil
	sessions[0].err = errors.New("pipe disconnected")
	pollAt(&r, now)
	if len(sessions) != 2 {
		t.Fatal("expected republish after disconnect")
	}
	running = false
	pollAt(&r, now)
	pollAt(&r, now)
	if sessions[1].clears != 1 {
		t.Fatal("expected one clear when Paint closes")
	}
	running = true
	pollAt(&r, now)
	if len(sessions) != 3 {
		t.Fatal("failed to reactivate")
	}
}

func TestReconnectBackoff(t *testing.T) {
	attempts := 0
	running := true
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (Sample, error) { return sample(running, document.Result{}), nil },
		Publish: func(discord.Activity) (Presence, error) { attempts++; return nil, errors.New("Discord closed") },
	}
	now := time.Now()
	for i, sec := range []int{2, 4, 8, 16, 30, 30} {
		pollAt(&r, now)
		now = now.Add(time.Duration(sec) * time.Second)
		pollAt(&r, now.Add(-time.Millisecond))
		if attempts != i+1 || !r.retryAt.Equal(now) {
			t.Fatalf("retry %d: attempts=%d, retryAt=%v, want %v", i, attempts, r.retryAt, now)
		}
	}
	running = false
	pollAt(&r, now)
	if r.backoff != 0 || !r.retryAt.IsZero() {
		t.Fatal("Paint exit did not reset backoff")
	}
}

func TestFailedObservationRemovesStaleDrawingTime(t *testing.T) {
	p := new(fakePresence)
	failure := errors.New("no snapshot")
	var err error = failure
	published := 0
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (Sample, error) { return sample(true, document.Result{Name: "Probe"}), err },
		Publish: func(a discord.Activity) (Presence, error) { published++; return p, nil },
	}
	now := time.Now()
	pollAt(&r, now)
	if published != 0 {
		t.Fatal("published without a valid process snapshot")
	}
	err = nil
	pollAt(&r, now)
	err = failure
	pollAt(&r, now.Add(discord.UpdateInterval))
	if r.state != monitor.StateUnknown || len(p.updates) != 1 || p.updates[0].Start != 0 || p.clears != 0 {
		t.Fatal("snapshot failure should remove the timer without claiming Paint closed", p)
	}
}

func TestShutdownClearsActivity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := new(fakePresence)
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (Sample, error) { return sample(true, document.Result{}), nil },
		Publish: func(discord.Activity) (Presence, error) { cancel(); return p, nil },
	}
	r.Run(ctx)
	if p.clears != 1 {
		t.Fatal("expected clear on context cancellation")
	}
}

func TestExitOnCloseWaitsForConfirmedPaint(t *testing.T) {
	for _, preview := range []bool{true, false} {
		calls := 0
		p := new(fakePresence)
		r := Runner{
			Log: slog.New(slog.DiscardHandler), ExitOnClose: true, Preview: preview,
			PollInterval: time.Millisecond, DormantInterval: time.Millisecond,
			Observe: func() (Sample, error) {
				calls++
				switch calls {
				case 1, 3:
					return Sample{}, errors.New("temporary failure")
				case 4:
					return sample(true, document.Result{Name: "Sketch"}), nil
				default:
					return Sample{}, nil
				}
			},
			Publish: func(discord.Activity) (Presence, error) { return p, nil },
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		r.Run(ctx)
		cancel()
		if calls != 5 || (!preview && p.clears != 1) || (preview && p.clears != 0) {
			t.Fatal(calls, p.clears)
		}
	}
}

func TestConfiguredPollGap(t *testing.T) {
	r := Runner{Log: slog.New(slog.DiscardHandler), PollInterval: time.Second, DormantInterval: 7 * time.Second}
	s := sample(true, document.Result{Name: "Art"})
	r.Observe = func() (Sample, error) { return s, nil }
	start := time.Now()
	if pollAt(&r, start) != time.Second {
		t.Fatal("active interval")
	}
	pollAt(&r, start.Add(4*time.Second))
	if !r.drawingSince.Equal(start.Add(4 * time.Second)) {
		t.Fatal("large gap counted")
	}
	s = Sample{}
	if pollAt(&r, start.Add(5*time.Second)) != 7*time.Second {
		t.Fatal("dormant interval")
	}
}

func TestPreviewUsesRealTransitionsWithoutPublishing(t *testing.T) {
	s := sample(true, document.Result{Name: "Probe"})
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Preview: true, IdleThreshold: 8 * time.Second,
		Observe: func() (Sample, error) { return s, nil },
		Publish: func(discord.Activity) (Presence, error) { t.Fatal("preview connected to Discord"); return nil, nil },
	}
	tick := func(sec int64, want monitor.ActivityState, start int64) {
		t.Helper()
		pollAt(&r, time.Unix(sec, 0))
		if r.state != want || (start == 0 && !r.drawingSince.IsZero()) || (start != 0 && r.drawingSince.Unix() != start) {
			t.Fatalf("at %d: state %s start %v, want %s start %d", sec, r.state, r.drawingSince, want, start)
		}
	}
	tick(100, monitor.StateDrawing, 100)
	s.Canvas.Width = 1024
	tick(102, monitor.StateDrawing, 100)
	s.Observation.IdleDuration = 8 * time.Second
	tick(104, monitor.StateIdle, 0)
	s.Observation.CSPForeground = false
	tick(106, monitor.StateBackground, 0)
	s.Observation.CSPForeground = true
	s.Observation.IdleDuration = 0
	tick(108, monitor.StateDrawing, 108)
	s.Canvas.HWND++
	tick(110, monitor.StateDrawing, 110)
	s.Canvas.Name = "next"
	tick(112, monitor.StateDrawing, 112)
	tick(600, monitor.StateDrawing, 600)
	s.Observation.Inconclusive = true
	tick(602, monitor.StateUnknown, 0)
	s = sample(false, document.Result{})
	tick(604, monitor.StateCSPClosed, 0)
}

func TestDrawingClockThroughCooldownAndReconnect(t *testing.T) {
	s := sample(true, document.Result{Name: "Probe"})
	p := new(fakePresence)
	var publishes []discord.Activity
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (Sample, error) { return s, nil },
		Publish: func(a discord.Activity) (Presence, error) {
			publishes = append(publishes, a)
			p = new(fakePresence)
			return p, nil
		},
	}
	tick := func(sec int64) { pollAt(&r, time.Unix(sec, 0)) }
	tick(100)
	s.Observation.CSPForeground = false
	tick(102)
	s.Observation.CSPForeground = true
	for sec := int64(104); sec <= 116; sec += 2 {
		tick(sec)
	}
	if len(p.updates) != 1 || p.updates[0].Start != 104 {
		t.Fatal("stale drawing timestamp", p.updates)
	}
	p.err = errors.New("broken pipe")
	tick(118)
	if len(publishes) != 2 || publishes[0].Start != 100 || publishes[1].Start != 104 {
		t.Fatal("reconnect changed the clock", publishes)
	}
	s.Observation.IdleDuration = DefaultIdleThreshold
	tick(134)
	if len(p.updates) != 1 || p.updates[0].Start != 0 || p.updates[0].State != "Idle / AFK" {
		t.Fatal("idle timer", p.updates)
	}
	s = sample(false, document.Result{})
	tick(136)
	if p.clears != 1 {
		t.Fatal("cooldown delayed clearing on exit")
	}
}

func TestChangedCanvasUsesLatestActivity(t *testing.T) {
	doc := document.Result{Name: "first"}
	p := new(fakePresence)
	var published []discord.Activity
	r := Runner{
		Log:       slog.New(slog.DiscardHandler),
		Observe:   func() (Sample, error) { return sample(true, doc), nil },
		Presenter: discord.Presenter{ShowName: true},
		Publish: func(a discord.Activity) (Presence, error) {
			published = append(published, a)
			return p, nil
		},
	}
	start := time.Now()
	pollAt(&r, start)
	doc.Name = "second"
	pollAt(&r, start.Add(time.Second))
	doc.Name = "third"
	pollAt(&r, start.Add(discord.UpdateInterval))
	for d := 2 * time.Second; d <= discord.UpdateInterval; d += 2 * time.Second {
		pollAt(&r, start.Add(discord.UpdateInterval+d))
	}
	if len(published) != 1 || len(p.updates) != 1 || p.updates[0].Details != "Drawing: third" {
		t.Fatal(published, p.updates)
	}
	doc = document.Result{}
	pollAt(&r, start.Add(3*discord.UpdateInterval))
	if len(p.updates) != 2 || p.updates[1].Details != "Switching Canvases" {
		t.Fatal("stale document", p.updates)
	}
	p.updateErr = errors.New("disconnected")
	doc = document.Result{Workspace: true}
	pollAt(&r, start.Add(4*discord.UpdateInterval))
	if p.clears != 1 || r.current != nil {
		t.Fatal("failed update did not discard connection")
	}
	pollAt(&r, start.Add(4*discord.UpdateInterval+activeInterval))
	if len(published) != 2 || published[1].State != "No active canvas" {
		t.Fatal(published)
	}
}

func TestCanvasPreviewHiddenWhenUnconfirmed(t *testing.T) {
	p := &fakePresence{}
	doc := document.Result{Name: "Art", Source: "caption"}
	const previewURL = "https://proj.supabase.co/storage/v1/object/public/csp-previews/abc.png"
	var published []discord.Activity
	r := Runner{
		Log:           slog.New(slog.DiscardHandler),
		Observe:       func() (Sample, error) { return sample(true, doc), nil },
		Presenter:     discord.Presenter{ShowName: true, Logo: "csp_logo"},
		CanvasPreview: &fakePreviewProvider{url: previewURL},
		Publish: func(a discord.Activity) (Presence, error) {
			published = append(published, a)
			return p, nil
		},
	}

	start := time.Now()
	pollAt(&r, start)
	if len(published) != 1 || published[0].Image != previewURL || published[0].SmallImage != "csp_logo" {
		t.Fatalf("expected Canvas Preview while drawing, got %+v", published)
	}

	doc = document.Result{}
	pollAt(&r, start.Add(discord.UpdateInterval))
	if len(p.updates) != 1 {
		t.Fatalf("expected 1 update when unconfirmed, got %+v", p.updates)
	}
	got := p.updates[0]
	if got.Details != "Switching Canvases" || got.Image != "csp_logo" || got.SmallImage != "" {
		t.Fatalf("expected Switching Canvases with plain csp_logo, got %+v", got)
	}
}
