package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
)

type fakePresence struct {
	err    error
	clears int
}

func (p *fakePresence) Poll() error  { return p.err }
func (p *fakePresence) Close() error { p.clears++; return nil }

func TestPaintLifecycle(t *testing.T) {
	var running bool
	var probeErr error
	var sessions []*fakePresence
	r := Runner{
		Log:          slog.New(slog.DiscardHandler),
		PaintRunning: func() (bool, error) { return running, probeErr },
		Publish: func() (Presence, error) {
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
		Log:          slog.New(slog.DiscardHandler),
		PaintRunning: func() (bool, error) { return running, nil },
		Publish:      func() (Presence, error) { attempts++; return nil, errors.New("Discord closed") },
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
		Log:          slog.New(slog.DiscardHandler),
		PaintRunning: func() (bool, error) { return true, nil },
		Publish:      func() (Presence, error) { cancel(); return p, nil },
	}
	r.Run(ctx)
	if p.clears != 1 {
		t.Fatal("expected clear on context cancellation")
	}
}
