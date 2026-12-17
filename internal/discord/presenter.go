package discord

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

const UpdateInterval = 15 * time.Second

// Activity contains only fields intended for Discord, never raw window titles.
type Activity struct {
	Details string
	State   string
	Start   int64  // Unix seconds. Zero omits timestamps entirely.
	Image   string // Static Developer Portal asset key.
}

type Presenter struct {
	Project              string
	ShowName             bool
	ShowProjectTime      bool
	HideDimensions       bool
	ShowDockedDimensions bool
	Logo, Workspace      string

	sent       Activity
	nextUpdate time.Time
}

// Due compares only public fields. Re-evaluate with the latest sample on each
// poll so a burst of changes never queues obsolete activities.
func (p *Presenter) Due(now time.Time, want Activity) bool {
	return want != p.sent && !now.Before(p.nextUpdate)
}

// Sent records only acknowledged updates. A new connection always publishes
// once before applying the cooldown.
func (p *Presenter) Sent(now time.Time, a Activity) {
	p.sent = a
	p.nextUpdate = now.Add(UpdateInterval)
}

func (p *Presenter) Activity(state monitor.ActivityState, doc document.Result, started time.Time, total time.Duration) Activity {
	label := p.Project
	if label == "" && p.ShowName {
		label = doc.Name
	}
	a := Activity{Details: "In Clip Studio Paint", Image: p.Logo}
	switch state {
	case monitor.StateCSPClosed:
		return Activity{}
	case monitor.StateCSPWorkspace:
		a.Details, a.State = "Browsing Clip Studio", "No active canvas"
		if p.Workspace != "" {
			a.Image = p.Workspace
		}
	case monitor.StateBackground:
		a.State = "Canvas open"
		if label != "" {
			a.State = limit(a.State + " · " + label)
		}
	case monitor.StateDrawing, monitor.StateIdle:
		if label != "" {
			a.Details = limit("Drawing: " + label)
		}
		if state == monitor.StateIdle {
			a.State = "Idle / AFK"
			return a
		}
		if label == "" {
			a.Details = "Currently Drawing"
		}
		if w, h := doc.Dimensions(p.ShowDockedDimensions); !p.HideDimensions && w > 0 && h > 0 {
			a.State = fmt.Sprintf("%d × %d px", w, h)
		}
		if p.ShowProjectTime && total > 0 {
			if a.State != "" {
				a.State += " · "
			}
			a.State += "Total: " + formatTime(total)
		}
		if !started.IsZero() {
			a.Start = started.Unix()
		}
	default:
		if p.Project != "" {
			a.Details = limit("Project · " + p.Project)
		}
	}
	return a
}

func formatTime(total time.Duration) string {
	minutes := total / time.Minute
	switch {
	case minutes == 0:
		return "<1m"
	case minutes < 60:
		return fmt.Sprintf("%dm", minutes)
	default:
		return fmt.Sprintf("%dh %dm", minutes/60, minutes%60)
	}
}

// Discord text fields have a 128-byte budget. Keep UTF-8 intact.
func limit(text string) string {
	if len(text) <= 128 {
		return text
	}
	n := 128 - len("…")
	for !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n] + "…"
}
