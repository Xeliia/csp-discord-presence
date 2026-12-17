package app

import (
	"context"
	"errors"
	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"log/slog"
	"testing"
	"time"
)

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

func TestPaintLifecycle(t *testing.T) {
	var running bool
	var probeErr error
	var sessions []*fakePresence
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (bool, document.Result, error) { return running, document.Result{}, probeErr },
		Publish: func(discord.Activity) (Presence, error) {
			p := new(fakePresence)
			sessions = append(sessions, p)
			return p, nil
		},
	}
	now := time.Now()
	if r.poll(now) != dormantInterval || len(sessions) != 0 {
		t.Fatal("published without Paint")
	}
	running = true
	if r.poll(now) != activeInterval {
		t.Fatal("expected active polling")
	}
	r.poll(now)
	if len(sessions) != 1 {
		t.Fatal("expected one publish while running")
	}
	running = false
	probeErr = errors.New("snapshot failed")
	r.poll(now)
	if sessions[0].clears != 0 {
		t.Fatal("snapshot error cleared presence")
	}
	running, probeErr = true, nil
	sessions[0].err = errors.New("pipe disconnected")
	r.poll(now)
	if len(sessions) != 2 {
		t.Fatal("expected republish after disconnect")
	}
	running = false
	r.poll(now)
	r.poll(now)
	if sessions[1].clears != 1 {
		t.Fatal("expected one clear when Paint closes")
	}
	running = true
	r.poll(now)
	if len(sessions) != 3 {
		t.Fatal("failed to reactivate")
	}
}

func TestReconnectBackoff(t *testing.T) {
	attempts := 0
	running := true
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (bool, document.Result, error) { return running, document.Result{}, nil },
		Publish: func(discord.Activity) (Presence, error) { attempts++; return nil, errors.New("Discord closed") },
	}
	now := time.Now()
	for i, sec := range []int{2, 4, 8, 16, 30, 30} {
		r.poll(now)
		now = now.Add(time.Duration(sec) * time.Second)
		r.poll(now.Add(-time.Millisecond))
		if attempts != i+1 || !r.retryAt.Equal(now) {
			t.Fatalf("retry %d: attempts=%d, retryAt=%v, want %v", i, attempts, r.retryAt, now)
		}
	}
	running = false
	r.poll(now)
	if r.backoff != 0 || !r.retryAt.IsZero() {
		t.Fatal("Paint exit did not reset backoff")
	}
}

func TestShutdownClearsActivity(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := new(fakePresence)
	r := Runner{
		Log:     slog.New(slog.DiscardHandler),
		Observe: func() (bool, document.Result, error) { return true, document.Result{}, nil },
		Publish: func(discord.Activity) (Presence, error) { cancel(); return p, nil },
	}
	r.Run(ctx)
	if p.clears != 1 {
		t.Fatal("expected clear on context cancellation")
	}
}

func TestChangedCanvasUsesLatestActivity(t *testing.T) {
	doc := document.Result{Name: "first"}
	p := new(fakePresence)
	var published []discord.Activity
	r := Runner{
		Log:       slog.New(slog.DiscardHandler),
		Observe:   func() (bool, document.Result, error) { return true, doc, nil },
		Presenter: discord.Presenter{ShowName: true},
		Publish: func(a discord.Activity) (Presence, error) {
			published = append(published, a)
			return p, nil
		},
	}
	start := time.Now()
	r.poll(start)
	doc.Name = "second"
	r.poll(start.Add(time.Second))
	doc.Name = "third"
	r.poll(start.Add(updateInterval))
	r.poll(start.Add(2 * updateInterval))
	if len(published) != 1 || len(p.updates) != 1 || p.updates[0].Details != "Canvas open · third" {
		t.Fatal(published, p.updates)
	}
	doc = document.Result{}
	r.poll(start.Add(3 * updateInterval))
	if len(p.updates) != 2 || p.updates[1].Details != "In Clip Studio Paint" {
		t.Fatal("stale document", p.updates)
	}
	p.updateErr = errors.New("disconnected")
	doc = document.Result{Workspace: true}
	r.poll(start.Add(4 * updateInterval))
	if p.clears != 1 || r.current != nil {
		t.Fatal("failed update did not discard connection")
	}
	r.poll(start.Add(4*updateInterval + activeInterval))
	if len(published) != 2 || published[1].State != "No active canvas" {
		t.Fatal(published)
	}
}
