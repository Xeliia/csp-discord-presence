// Package tracker accounts for confirmed drawing intervals independently of Discord.
package tracker

import (
	"regexp"
	"strings"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

type History interface {
	Begin(storage.Project, time.Time) (storage.Session, error)
	Save(int64, time.Duration, time.Time, bool) error
}

type Tracker struct {
	History            History
	TrackUnsaved       bool
	CheckpointInterval time.Duration

	session        storage.Session
	key            string
	last           time.Time
	elapsed, saved time.Duration
}

// Continuous guards both clocks because the monotonic clock can stop in sleep.
func Continuous(last, now time.Time, interval time.Duration) bool {
	delta := now.Sub(last)
	wall := now.Round(0).Sub(last.Round(0))
	return !last.IsZero() && delta >= 0 && delta <= 3*interval && wall >= 0 && wall <= 3*interval
}

// Paint does not expose save status. Skip common default names conservatively.
var defaultName = regexp.MustCompile(`(?i)^(illustration|untitled|canvas)([ _-]?[0-9]+)?$`)

func project(doc document.Result, trackUnsaved bool) storage.Project {
	name := strings.TrimSpace(doc.Name)
	if !document.ValidLabel(name) || (!trackUnsaved && defaultName.MatchString(name)) {
		return storage.Project{}
	}
	p := storage.Project{Key: "name:" + strings.ToLower(name), Name: name}
	if doc.Source == "caption" && doc.Width > 0 && doc.Height > 0 {
		p.Width, p.Height = doc.Width, doc.Height
	}
	return p
}

// Record receives samples eligible under the user's tracking policy.
// A state change, canvas switch or polling gap begins a new period.
func (t *Tracker) Record(now time.Time, doc document.Result, newPeriod bool) (time.Duration, error) {
	p := project(doc, t.TrackUnsaved)
	if newPeriod || p.Key != t.key {
		if err := t.Stop(); err != nil {
			return 0, err
		}
	}
	if p.Key == "" {
		return 0, nil
	}
	if t.key == "" {
		session, err := t.History.Begin(p, now)
		if err != nil {
			return 0, err
		}
		t.session, t.key, t.last = session, p.Key, now
	}
	t.elapsed += now.Sub(t.last)
	t.last = now
	interval := t.CheckpointInterval
	if interval <= 0 {
		interval = time.Minute
	}
	if t.elapsed-t.saved >= interval {
		if err := t.History.Save(t.session.ID, t.elapsed, t.last, false); err != nil {
			return 0, err
		}
		t.saved = t.elapsed
	}
	return t.session.PriorTotal + t.elapsed, nil
}

// Stop finishes at the last confirmed sample, never at the next idle check.
func (t *Tracker) Stop() error {
	if t.key == "" {
		return nil
	}
	if err := t.History.Save(t.session.ID, t.elapsed, t.last, true); err != nil {
		return err
	}
	t.key, t.elapsed, t.saved = "", 0, 0
	return nil
}
