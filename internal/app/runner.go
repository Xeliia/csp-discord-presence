package app

import (
	"context"
	"log/slog"
	"time"
)

const (
	activeInterval  = 2 * time.Second
	dormantInterval = 5 * time.Second
	maxRetry        = 30 * time.Second
)

// Presence is a single activity. A failed Poll discards the connection.
type Presence interface {
	Poll() error
	Close() error
}

type Runner struct {
	Log          *slog.Logger
	PaintRunning func() (bool, error)
	Publish      func() (Presence, error)

	current Presence
	retryAt time.Time
	backoff time.Duration
}

func (r *Runner) Run(ctx context.Context) {
	defer r.clear()
	for ctx.Err() == nil {
		delay := r.poll(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (r *Runner) poll(now time.Time) time.Duration {
	running, err := r.PaintRunning()
	if err != nil {
		// A failed snapshot is not evidence of a Paint exit.
		r.Log.Warn("cannot check Paint", "error", err)
		return dormantInterval
	}
	if !running {
		r.clear()
		r.retryAt = time.Time{}
		r.backoff = 0
		return dormantInterval
	}
	if r.current != nil {
		if err := r.current.Poll(); err != nil {
			r.Log.Warn("Discord disconnected", "error", err)
			r.current = nil
		} else {
			return activeInterval
		}
	}
	if now.Before(r.retryAt) {
		return activeInterval
	}
	p, err := r.Publish()
	if err != nil {
		r.backoff = min(maxRetry, max(activeInterval, r.backoff*2))
		r.retryAt = now.Add(r.backoff)
		r.Log.Warn("cannot publish presence", "error", err, "retry", r.backoff)
		return activeInterval
	}
	r.current = p
	r.backoff = 0
	r.retryAt = time.Time{}
	r.Log.Info("Discord presence active")
	return activeInterval
}

func (r *Runner) clear() {
	if r.current == nil {
		return
	}
	if err := r.current.Close(); err != nil {
		r.Log.Warn("could not confirm presence removal", "error", err)
	} else {
		r.Log.Info("Discord presence stopped")
	}
	r.current = nil
}
