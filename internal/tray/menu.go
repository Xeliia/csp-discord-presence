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
		if s.Hidden {
			return "Drawing"
		}
		return "Drawing  ·  " + s.DrawingElapsed.Truncate(time.Second).String()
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

func menu(s app.Status, day storage.Day, readErr error) []item {
	entries := []item{{label: "CSP Presence  ·  " + activity(s)}, {label: connection(s)}, {}}
	switch {
	case !s.Tracking:
		entries = append(entries, item{label: "History off"})
	case s.TrackingUnavailable:
		entries = append(entries, item{label: "Tracking unavailable"})
	case readErr != nil:
		entries = append(entries, item{label: "Today's history unavailable"})
	default:
		entries = append(entries, item{label: "Today  ·  " + day.Duration.Truncate(time.Second).String()},
			item{label: plural(day.Projects, "project") + "  ·  " + plural(day.Sessions, "session")})
	}
	if s.Retrying {
		entries = append(entries, item{label: "History paused · retrying"})
	}
	if s.CanvasOnly && s.Tracking && !s.Paused && !s.TrackingUnavailable {
		entries = append(entries, item{label: "Name unreadable · project time not saved"})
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
