package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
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

// PreviewProvider manages the opt-in Canvas Preview image lifecycle.
type PreviewProvider interface {
	Sync(ctx context.Context, enabled bool, state monitor.ActivityState, canvasKey string, hwnd uintptr, source string) string
	Clear(ctx context.Context)
}

type Runner struct {
	Log                        *slog.Logger
	Observe                    func() (Sample, error)
	IdleThreshold              time.Duration
	PollInterval               time.Duration
	DormantInterval            time.Duration
	ExitOnClose                bool
	CountBackground, CountIdle bool
	Presenter                  discord.Presenter
	Publish                    func(discord.Activity) (Presence, error)
	Preview                    bool
	Tracker                    *tracker.Tracker
	OnPaintClosed              func() error
	Controls                   *Controls
	WhilePaused                func() (bool, error)
	CanvasPreview              PreviewProvider

	current        Presence
	clearFailed    bool
	seenPaint      bool
	paintRunning   bool
	retryAt        time.Time
	backoff        time.Duration
	lastPoll       time.Time
	state          monitor.ActivityState
	canvas         canvasKey
	drawingSince   time.Time
	sessionElapsed time.Duration
	projectTotal   time.Duration
	projectTracked bool
	workTime       document.WorkTime
	historyRetryAt time.Time
	historyBackoff time.Duration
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
	defer r.clearPreview(ctx)
	defer r.stopTracking()
	var wake <-chan struct{}
	if r.Controls != nil {
		wake = r.Controls.wake
	}
	for ctx.Err() == nil {
		delay := r.poll(ctx, time.Now)
		if r.ExitOnClose && r.seenPaint && r.state == monitor.StateCSPClosed {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-wake:
		case <-time.After(delay):
		}
	}
}

func (r *Runner) activeDelay() time.Duration {
	if r.PollInterval > 0 {
		return r.PollInterval
	}
	return activeInterval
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
	if r.Preview && s.Canvas.WorkTime.Enabled && (s.Canvas.WorkTime != r.workTime || key != r.canvas) {
		r.Log.Info("Paint Work time", "confirmed", s.Canvas.WorkTime.Known, "value", s.Canvas.WorkTime.String())
	}
	// Opening the tray moves focus. Retain only the last local reading on
	// that same canvas. Discord always receives the fresh sample below.
	if state != monitor.StateBackground || key != r.canvas {
		r.workTime = s.Canvas.WorkTime
	}
	if key != r.canvas || state == monitor.StateUnknown || state == monitor.StateCSPClosed || state == monitor.StateCSPWorkspace || state == monitor.StateMainMenu {
		r.sessionElapsed, r.projectTotal, r.projectTracked = 0, 0, false
		if r.Tracker != nil {
			r.Tracker.ResetVisit()
		}
	}
	// A Discord timestamp is a wall-clock instant. Restart it after a long
	// gap, even on machines whose monotonic clock stops during sleep.
	interrupted := state != r.state || key != r.canvas || !tracker.Continuous(r.lastPoll, now, r.activeDelay())
	newDrawing := state == monitor.StateDrawing && interrupted
	if newDrawing {
		r.drawingSince = now
		r.sessionElapsed = 0
	} else if state == monitor.StateDrawing {
		// Local time continues even when the user hides the public timer.
		r.sessionElapsed += now.Sub(r.lastPoll)
	} else {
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
	return interrupted
}

func (r *Runner) stopTracking() {
	if r.Tracker != nil {
		if err := r.Tracker.Stop(); err != nil {
			r.Log.Warn("could not finish drawing session", "error", err)
		}
	}
}

// Leave the failed checkpoint frozen until it can be closed. The next
// session starts at a fresh sample, so a switch during a lock cannot mix
// two projects or credit time spent waiting for storage.
func (r *Runner) track(now time.Time, sample Sample, newPeriod bool) time.Duration {
	if r.Preview || r.Tracker == nil || now.Before(r.historyRetryAt) {
		return 0
	}
	var total time.Duration
	var err error
	if !r.historyRetryAt.IsZero() {
		err = r.Tracker.Stop()
		newPeriod = true
	}
	if err == nil {
		if r.state == monitor.StateDrawing || (r.CountIdle && r.state == monitor.StateIdle) ||
			(r.CountBackground && r.state == monitor.StateBackground) {
			total, err = r.Tracker.Record(now, sample.Canvas.Result, newPeriod)
		} else {
			err = r.Tracker.Stop()
		}
	}
	if storage.Retryable(err) {
		r.historyBackoff = min(maxRetry, max(2*time.Second, 2*r.historyBackoff))
		r.historyRetryAt = now.Add(r.historyBackoff)
		r.Log.Warn("history paused, will retry", "error", err, "retry", r.historyBackoff)
		return 0
	}
	if err != nil {
		r.Log.Warn("project tracking disabled until restart", "error", err)
		r.stopTracking()
		r.Tracker = nil
	} else if !r.historyRetryAt.IsZero() {
		r.Log.Info("history writes resumed")
	}
	r.historyRetryAt = time.Time{}
	r.historyBackoff = 0
	return total
}

func (r *Runner) poll(ctx context.Context, clock func() time.Time) time.Duration {
	if r.Controls != nil {
		defer r.report()
	}
	active := r.activeDelay()
	dormant := r.DormantInterval
	if dormant <= 0 {
		dormant = dormantInterval
	}
	status := r.Controls.Snapshot()
	if status.Paused || status.Hidden {
		r.clear()
		r.clearPreview(ctx)
		r.retryAt = time.Time{}
		r.backoff = 0
	} else if !status.PreviewEnabled {
		r.clearPreview(ctx)
	}
	var sample Sample
	var observeErr error
	if !status.Paused {
		sample, observeErr = r.Observe()
		if ctx.Err() != nil {
			return dormant
		}
		// A click can arrive while waiting for a title reader.
		status = r.Controls.Snapshot()
		if status.Hidden || status.Paused {
			r.clear()
			r.clearPreview(ctx)
		} else if !status.PreviewEnabled {
			r.clearPreview(ctx)
		}
	}
	if status.Paused {
		// Preserve exit-on-close while skipping window titles, OCR and idle input.
		running := r.seenPaint
		if r.WhilePaused != nil {
			running, observeErr = r.WhilePaused()
		}
		sample = Sample{Observation: monitor.Observation{CSPRunning: running, Inconclusive: true}}
	}
	if observeErr != nil {
		// Avoid starting a new activity or keeping a stale drawing timer
		// running through repeated snapshot failures.
		r.Log.Warn("cannot check Paint", "error", observeErr)
		sample = Sample{Observation: monitor.Observation{CSPRunning: true, Inconclusive: true}}
	} else if sample.Observation.CSPRunning {
		r.seenPaint = true
	} else if r.ExitOnClose && r.seenPaint {
		// One-shot mode ends when Paint exits even if Start stays open.
		sample.Observation.MainMenu = false
	}
	now := clock()
	firstPaintPoll := !r.paintRunning
	paintEnded := r.paintRunning && !sample.Observation.CSPRunning
	if observeErr == nil {
		r.paintRunning = sample.Observation.CSPRunning
	}
	newPeriod := r.evaluate(now, sample)
	retrying := !r.historyRetryAt.IsZero()
	total := r.track(now, sample, newPeriod)
	// Keep the last total for this canvas when opening the tray switches
	// focus. A failed write may still belong to the previous project.
	if r.Tracker == nil || !r.historyRetryAt.IsZero() {
		r.projectTotal, r.projectTracked = 0, false
	} else if r.Tracker.Progress().ID != 0 {
		r.projectTotal, r.projectTracked = total, true
	} else if r.state == monitor.StateDrawing {
		r.projectTotal, r.projectTracked = 0, false
	}
	if observeErr != nil && r.current == nil {
		return dormant
	}
	if paintEnded {
		// Clear the old project immediately even if Start is still visible.
		r.clear()
		r.clearPreview(ctx)
	}
	if paintEnded || (retrying && !sample.Observation.CSPRunning) {
		if r.historyRetryAt.IsZero() && r.OnPaintClosed != nil {
			if err := r.OnPaintClosed(); err != nil {
				r.Log.Warn("could not release history", "error", err)
			}
		}
	}
	if r.state == monitor.StateCSPClosed {
		r.clear()
		r.clearPreview(ctx)
		r.retryAt = time.Time{}
		r.backoff = 0
		return dormant
	}
	if status.Paused {
		r.clearPreview(ctx)
		return dormant
	}
	if status.Hidden {
		r.clearPreview(ctx)
		r.drawingSince = time.Time{}
		return active
	}
	if r.Preview || r.Publish == nil {
		return active
	}

	if r.current != nil {
		if err := r.current.Poll(); err != nil {
			r.Log.Warn("Discord disconnected", "error", err)
			r.current = nil
		}
	}
	// A SQLite retry or IPC read may have delayed this poll. Recheck before
	// sending an update or opening a connection.
	if latest := r.Controls.Snapshot(); latest.Hidden || latest.Paused || ctx.Err() != nil {
		r.clear()
		r.clearPreview(ctx)
		r.drawingSince = time.Time{}
		return active
	}
	// Showing activity again starts a fresh public timer. Local accounting
	// remains continuous across the hidden period.
	if r.state == monitor.StateDrawing && r.drawingSince.IsZero() {
		r.drawingSince = now
	}
	var publicTotal *time.Duration
	if r.projectTracked {
		publicTotal = &r.projectTotal
	}
	want := r.Presenter.Activity(r.state, sample.Canvas.Result, r.drawingSince, publicTotal)
	if url := r.syncPreview(ctx, status, sample); url != "" {
		want.Image = url
	}
	if r.current != nil {
		if !r.Presenter.Due(now, want) {
			return active
		}
		if err := r.current.Update(want); err != nil {
			r.clear()
			r.retry(clock(), err)
		} else {
			r.Presenter.Sent(clock(), want)
		}
		return active
	}
	if observeErr != nil || now.Before(r.retryAt) {
		return active
	}
	// Give a new OCR candidate one poll to settle before starting Discord's
	// 15-second cooldown with a generic activity. Never delay indefinitely.
	if firstPaintPoll && sample.Pending {
		return active
	}
	p, err := r.Publish(want)
	if err != nil {
		r.retry(clock(), err)
		return active
	}
	r.current = p
	r.clearFailed = false
	r.Presenter.Sent(clock(), want)
	r.backoff = 0
	r.retryAt = time.Time{}
	r.Log.Info("Discord desktop acknowledged activity", "profile_visibility", "unverified")
	return active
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
		r.clearFailed = true
		r.Log.Warn("could not confirm presence removal", "error", err)
	} else {
		r.clearFailed = false
		r.Log.Info("Discord presence stopped")
	}
	r.current = nil
}

func (r *Runner) syncPreview(ctx context.Context, status Status, sample Sample) string {
	if r.CanvasPreview == nil || r.Preview || r.Publish == nil {
		return ""
	}
	if !status.PreviewEnabled || status.Hidden || status.Paused || !sample.Canvas.HasCanvas() {
		r.CanvasPreview.Clear(ctx)
		return ""
	}
	key := fmt.Sprintf("%d:%#x:%s", r.canvas.pid, r.canvas.hwnd, r.canvas.name)
	return r.CanvasPreview.Sync(ctx, true, r.state, key, sample.Canvas.HWND, sample.Canvas.Source)
}

func (r *Runner) clearPreview(ctx context.Context) {
	if r.CanvasPreview != nil {
		r.CanvasPreview.Clear(ctx)
	}
}
