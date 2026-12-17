package app

import (
	"sync"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

// Status is safe to show while sharing a screen. Do not add document names,
// keys, paths, IPC responses or other identifying metadata.
type Status struct {
	State                         monitor.ActivityState
	Discord, Tracking             bool
	Paused, Hidden                bool
	Connected, ClearFailed        bool
	TrackingUnavailable, Retrying bool
	Progress                      storage.Progress
	DrawingElapsed                time.Duration
	ProjectTotal                  time.Duration
	ProjectTracked                bool
	WorkTime                      document.WorkTime
	CanvasOnly                    bool
}

// Controls bridges the Windows message thread and the watcher. Only the
// watcher owns SQLite writes, the current canvas and the Discord connection.
type Controls struct {
	mu     sync.Mutex
	status Status
	wake   chan struct{}
}

func NewControls(discord, tracking bool) *Controls {
	return &Controls{status: Status{Discord: discord, Tracking: tracking}, wake: make(chan struct{}, 1)}
}

func (c *Controls) Snapshot() Status {
	if c == nil {
		return Status{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

func (c *Controls) TogglePause()   { c.toggle(true) }
func (c *Controls) TogglePrivacy() { c.toggle(false) }

func (c *Controls) toggle(pause bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pause {
		c.status.Paused = !c.status.Paused
	} else if c.status.Discord {
		c.status.Hidden = !c.status.Hidden
	}
	// Coalesce rapid clicks, keeping the latest values.
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (r *Runner) report() {
	c := r.Controls
	c.mu.Lock()
	defer c.mu.Unlock()
	s := &c.status
	s.State = r.state
	s.CanvasOnly = r.state == monitor.StateDrawing && r.canvas.name == ""
	s.DrawingElapsed = r.sessionElapsed
	s.ProjectTotal, s.ProjectTracked = r.projectTotal, r.projectTracked
	s.WorkTime = r.workTime
	s.Connected = r.current != nil
	s.ClearFailed = r.clearFailed
	s.TrackingUnavailable = s.Tracking && r.Tracker == nil
	s.Retrying = !r.historyRetryAt.IsZero()
	s.Progress = r.Tracker.Progress()
}
