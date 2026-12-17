package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/tracker"
)

const (
	activeInterval       = 2 * time.Second
	dormantInterval      = 5 * time.Second
	maxRetry             = 30 * time.Second
	DefaultIdleThreshold = 5 * time.Minute
)

// Presence is a single activity. A failed Poll discards the connection.
type Presence interface {
	Poll() error
	Update(discord.Activity) error
	Close() error
}

type Runner struct {
	Log           *slog.Logger
	Observe       func() (Sample, error)
	IdleThreshold time.Duration
	Presenter     discord.Presenter
	Publish       func(discord.Activity) (Presence, error)
	Preview       bool
	Tracker       *tracker.Tracker

	current      Presence
	retryAt      time.Time
	backoff      time.Duration
	lastPoll     time.Time
	state        monitor.ActivityState
	canvas       canvasKey
	drawingSince time.Time
}

// Keep the timer stable through zoom, resize, save markers and IPC reconnects.
// Public aliases have no bearing on which canvas is active.
type canvasKey struct {
	pid  uint32
	hwnd uintptr
	name string
}

func (r *Runner) Run(ctx context.Context) {
	defer r.clear()
	defer r.stopTracking()
	for ctx.Err() == nil {
		delay := r.poll(time.Now)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

// Evaluate every local sample independently of Discord availability and rate
// limits. A brief interruption still ends the previous drawing interval.
func (r *Runner) evaluate(now time.Time, s Sample) bool {
	threshold := r.IdleThreshold
	if threshold == 0 {
		threshold = DefaultIdleThreshold
	}
	state := monitor.EvaluateState(s.Observation, threshold)
	key := canvasKey{s.Canvas.PID, s.Canvas.HWND, s.Canvas.Name}
	// A Discord timestamp is a wall-clock instant. Restart it after a long
	// gap, even on machines whose monotonic clock stops during sleep.
	interrupted := r.drawingSince.IsZero() || key != r.canvas || !tracker.Continuous(r.lastPoll, now, activeInterval)
	newDrawing := state == monitor.StateDrawing && interrupted
	if newDrawing {
		r.drawingSince = now
	} else if state != monitor.StateDrawing {
		r.drawingSince = time.Time{}
	}
	if state != r.state || newDrawing || r.lastPoll.IsZero() {
		label := string(state)
		if state == monitor.StateUnknown {
			label = "Unconfirmed"
		}
		r.Log.Info("activity changed", "state", label)
	}
	r.state, r.canvas, r.lastPoll = state, key, now
	return newDrawing
}

func (r *Runner) stopTracking() {
	if r.Tracker != nil {
		if err := r.Tracker.Stop(); err != nil {
			r.Log.Warn("could not finish drawing session", "error", err)
		}
	}
}

func (r *Runner) poll(clock func() time.Time) time.Duration {
	sample, observeErr := r.Observe()
	if observeErr != nil {
		// Avoid starting a new activity or keeping a stale drawing timer
		// running through repeated snapshot failures.
		r.Log.Warn("cannot check Paint", "error", observeErr)
		sample = Sample{Observation: monitor.Observation{CSPRunning: true, Inconclusive: true}}
	}
	now := clock()
	newDrawing := r.evaluate(now, sample)
	var total time.Duration
	if !r.Preview && r.Tracker != nil {
		var err error
		if r.state == monitor.StateDrawing {
			total, err = r.Tracker.Draw(now, sample.Canvas.Result, newDrawing)
		} else {
			err = r.Tracker.Stop()
		}
		if err != nil {
			r.Log.Warn("project tracking disabled until restart", "error", err)
			r.stopTracking()
			r.Tracker = nil
		}
	}
	if observeErr != nil && r.current == nil {
		return dormantInterval
	}
	if r.state == monitor.StateCSPClosed {
		r.clear()
		r.retryAt = time.Time{}
		r.backoff = 0
		return dormantInterval
	}
	if r.Preview {
		return activeInterval
	}

	want := r.Presenter.Activity(r.state, sample.Canvas.Result, r.drawingSince, total)
	if r.current != nil {
		if err := r.current.Poll(); err != nil {
			r.Log.Warn("Discord disconnected", "error", err)
			r.current = nil
		}
	}
	if r.current != nil {
		if !r.Presenter.Due(now, want) {
			return activeInterval
		}
		if err := r.current.Update(want); err != nil {
			r.clear()
			r.retry(clock(), err)
		} else {
			r.Presenter.Sent(clock(), want)
		}
		return activeInterval
	}
	if observeErr != nil || now.Before(r.retryAt) {
		return activeInterval
	}
	p, err := r.Publish(want)
	if err != nil {
		r.retry(clock(), err)
		return activeInterval
	}
	r.current = p
	r.Presenter.Sent(clock(), want)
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
}
