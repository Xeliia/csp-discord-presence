package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
)

const (
	activeInterval  = 2 * time.Second
	dormantInterval = 5 * time.Second
	maxRetry        = 30 * time.Second
	updateInterval  = 15 * time.Second
)

// Presence is a single activity. A failed Poll discards the connection.
type Presence interface {
	Poll() error
	Update(discord.Activity) error
	Close() error
}

type Runner struct {
	Log       *slog.Logger
	Observe   func() (bool, document.Result, error)
	Presenter discord.Presenter
	Publish   func(discord.Activity) (Presence, error)

	current    Presence
	retryAt    time.Time
	backoff    time.Duration
	sent       discord.Activity
	nextUpdate time.Time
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
	running, doc, err := r.Observe()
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
	want := r.Presenter.Activity(doc)
	if r.current != nil {
		if err := r.current.Poll(); err != nil {
			r.Log.Warn("Discord disconnected", "error", err)
			r.current = nil
		} else if want == r.sent || now.Before(r.nextUpdate) {
			return activeInterval
		} else if err := r.current.Update(want); err != nil {
			r.clear()
			r.retry(now, err)
			return activeInterval
		} else {
			r.sent = want
			r.nextUpdate = now.Add(updateInterval)
			return activeInterval
		}
	}
	if now.Before(r.retryAt) {
		return activeInterval
	}
	p, err := r.Publish(want)
	if err != nil {
		r.retry(now, err)
		return activeInterval
	}
	r.current = p
	r.sent = want
	r.nextUpdate = now.Add(updateInterval)
	r.backoff = 0
	r.retryAt = time.Time{}
	r.Log.Info("Discord presence active")
	return activeInterval
}

func (r *Runner) retry(now time.Time, err error) {
	r.backoff = min(maxRetry, max(activeInterval, r.backoff*2))
	r.retryAt = now.Add(r.backoff)
	r.Log.Warn("cannot publish presence", "error", err, "retry", r.backoff)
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
	r.sent = discord.Activity{}
}
