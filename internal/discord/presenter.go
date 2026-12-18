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
	Details    string
	State      string
	Start      int64  // Unix seconds. Zero omits timestamps entirely.
	Image      string // Static Developer Portal asset key or HTTPS preview URL.
	SmallImage string // Optional small corner badge asset key.
	SmallText  string // Optional hover tooltip for SmallImage.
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

// A nil total means no local project is tracked. Paint's Work time has
// its own source and does not depend on local tracking.
func (p *Presenter) Activity(state monitor.ActivityState, doc document.Result, started time.Time, total *time.Duration) Activity {
	label := p.Project
	if label == "" && p.ShowName {
		label = doc.Name
	}
	a := Activity{Details: "In Clip Studio Paint", Image: p.Logo}
	switch state {
	case monitor.StateCSPClosed:
		return Activity{}
	case monitor.StateMainMenu, monitor.StateCSPWorkspace:
		a.Details, a.State = "Browsing Clip Studio", "No active canvas"
		if state == monitor.StateMainMenu {
			a.Details, a.State = "In Main Menu", "Picking or creating a canvas"
		}
		if p.Workspace != "" {
			a.Image = p.Workspace
		}
	case monitor.StateBackground, monitor.StateIdle:
		a.Details, a.State = "Canvas open", "In background"
		if label != "" {
			a.Details = limit("Canvas: " + label)
		}
		if state == monitor.StateIdle {
			a.State = "Idle / AFK"
		}
	case monitor.StateDrawing:
		a.Details = "Currently Drawing"
		if label != "" {
			a.Details = limit("Drawing: " + label)
		}
		if w, h := doc.Dimensions(p.ShowDockedDimensions); !p.HideDimensions && w > 0 && h > 0 {
			a.State = fmt.Sprintf("%d × %d px", w, h)
		}
		if p.ShowProjectTime {
			var label string
			switch {
			case doc.WorkTime.Known:
				label = "Work time: " + doc.WorkTime.String()
			case !doc.WorkTime.Enabled && total != nil:
				label = "Tracked: " + formatTime(*total)
			}
			if label != "" {
				if a.State != "" {
					a.State += " · "
				}
				a.State += label
			}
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
