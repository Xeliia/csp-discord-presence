// Package tray provides native notification-area controls for the watcher.
package tray

import (
	"fmt"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

const (
	privacy = 1 + iota
	pause
	quit
	calibrate
	forgetWork
	setupPreview
	uploadPreview
	removePreview
	forgetPreview
	calibrateCanvas
	forgetCanvas
	openSettings
)

type item struct {
	label   string
	command int
	checked bool
}

func activity(s app.Status) string {
	switch {
	case s.Paused:
		return "Paused"
	case s.State == monitor.StateCSPClosed:
		return "Waiting for Clip Studio"
	case s.State == monitor.StateMainMenu:
		return "Main menu"
	case s.State == monitor.StateCSPWorkspace:
		return "Workspace"
	case s.State == monitor.StateBackground:
		return "In background"
	case s.State == monitor.StateDrawing:
		return "Drawing"
	case s.State == monitor.StateIdle:
		return "Idle"
	default:
		return "No confirmed canvas"
	}
}

func connection(s app.Status) string {
	switch {
	case !s.Discord:
		return "Discord off"
	case s.ClearFailed:
		return "Discord clear unconfirmed"
	case s.Connected && (s.Hidden || s.Paused):
		return "Hiding activity…"
	case s.Hidden || s.Paused:
		return "Discord hidden"
	case s.Connected:
		return "Discord connected"
	case s.State == monitor.StateCSPClosed:
		return "Discord on standby"
	default:
		return "Waiting for Discord"
	}
}

func plural(n int, unit string) string {
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func durationLabel(d time.Duration) string {
	seconds := d / time.Second
	if seconds >= 3600 {
		return fmt.Sprintf("%dh %02dm %02ds", seconds/3600, seconds/60%60, seconds%60)
	}
	if seconds >= 60 {
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%ds", seconds)
}

func canvasTimes(s app.Status) []item {
	if s.Paused || (s.State != monitor.StateDrawing && s.State != monitor.StateBackground && s.State != monitor.StateIdle) {
		return nil
	}
	var rows []item
	if s.State == monitor.StateDrawing {
		rows = append(rows, item{label: "This session  ·  " + durationLabel(s.DrawingElapsed)})
	} else if s.DrawingElapsed > 0 {
		rows = append(rows, item{label: "Last session  ·  " + durationLabel(s.DrawingElapsed)})
	}
	if s.WorkTime.Known {
		rows = append(rows, item{label: "Paint Work time  ·  " + s.WorkTime.String()})
	} else if s.WorkTime.Enabled {
		rows = append(rows, item{label: "Paint Work time unavailable"})
	}
	if s.Tracking && !s.TrackingUnavailable && !s.Retrying {
		switch {
		case s.ProjectTracked:
			rows = append(rows, item{label: "Tracked here  ·  " + durationLabel(s.ProjectTotal)})
		case s.CanvasOnly:
			rows = append(rows, item{label: "Name unreadable · project time not saved"})
		case s.State == monitor.StateDrawing:
			rows = append(rows, item{label: "Project excluded from history"})
		}
	}
	return rows
}

func menu(s app.Status, day storage.Day, readErr error) []item {
	entries := []item{{label: "CSP Presence  ·  " + activity(s)}, {label: connection(s)}, {}}
	if rows := canvasTimes(s); len(rows) > 0 {
		entries = append(entries, rows...)
		entries = append(entries, item{})
	}
	switch {
	case !s.Tracking:
		entries = append(entries, item{label: "History off"})
	case s.TrackingUnavailable:
		entries = append(entries, item{label: "Tracking unavailable"})
	case readErr != nil:
		entries = append(entries, item{label: "Today's history unavailable"})
	default:
		entries = append(entries, item{label: "Today  ·  " + durationLabel(day.Duration)},
			item{label: plural(day.Projects, "project") + "  ·  " + plural(day.Sessions, "session")})
	}
	if s.Retrying {
		entries = append(entries, item{label: "History paused · retrying"})
	}
	entries = append(entries, item{})
	if s.Discord {
		entries = append(entries, item{label: "Hide Discord activity", command: privacy, checked: s.Hidden})
	}
	label := "Pause watcher"
	if s.Paused {
		label = "Resume watcher"
	}
	return append(entries, item{label: label, command: pause}, item{}, item{label: "Exit CSP Presence", command: quit})
}
