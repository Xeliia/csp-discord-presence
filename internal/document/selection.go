package document

import (
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

const (
	pendingLifetime          = 30 * time.Second
	backgroundDockedLifetime = 30 * time.Minute
)

// Selection identifies the Paint window where a document was last confirmed.
// A display name alone cannot distinguish two separate floating canvases.
type Selection struct {
	Result
	PID  uint32
	HWND uintptr
}

func (s Selection) HasCanvas() bool {
	return s.Name != "" || s.CanvasOnly
}

// Resolver follows a known canvas into the background without running OCR
// there. Never select a document by enumeration order.
type Resolver struct {
	Detector     Detector
	PollInterval time.Duration
	last         Selection
	pending      Selection
	confirmedAt  time.Time
	seenAt       time.Time
}

func sameMainForeground(windows []monitor.Window, last Selection) bool {
	if last.Source != "ocr" || last.Name == "" {
		return false
	}
	for _, w := range windows {
		if w.Foreground && w.Parent == 0 && !w.Minimized {
			return w.PID == last.PID && w.HWND == last.HWND &&
				w.ClassName == mainClass && w.Title == "CLIP STUDIO PAINT"
		}
	}
	return false
}

func (r *Resolver) Resolve(s monitor.Snapshot) Selection {
	return r.resolveAt(s, time.Now())
}

// Pending reports a candidate waiting for its second foreground poll.
func (r *Resolver) Pending() bool { return r.pending.HasCanvas() }

func (r *Resolver) resolveAt(s monitor.Snapshot, now time.Time) Selection {
	defer func() { r.seenAt = now }()
	pending := r.pending
	r.pending = Selection{}
	// Only a foreground reading can renew a docked title. Use wall time too
	// because some Windows clocks exclude time spent in sleep.
	age := now.Round(0).Sub(r.confirmedAt.Round(0))
	pendingLife := pendingLifetime
	if s.Focus == monitor.FocusPaint {
		pendingLife = max(pendingLife, 3*r.PollInterval)
	}
	if age < 0 || age >= pendingLife || now.Sub(r.confirmedAt) >= pendingLife {
		pending = Selection{}
	}
	if r.last.Source == "ocr" {
		if age < 0 || age >= backgroundDockedLifetime || now.Sub(r.confirmedAt) >= backgroundDockedLifetime {
			r.last = Selection{}
		} else if s.Focus == monitor.FocusPaint && !r.seenAt.IsZero() {
			gap := now.Round(0).Sub(r.seenAt.Round(0))
			if gap < 0 || gap >= pendingLife || now.Sub(r.seenAt) >= pendingLife {
				r.last = Selection{}
			}
		}
	}
	switch {
	case !s.Running:
		r.last = Selection{}
	case s.Focus == monitor.FocusPaint:
		next := r.focused(s.Windows)
		sameMain := sameMainForeground(s.Windows, r.last)
		if sameMain && next == (Selection{}) {
			r.confirmedAt = now
			return r.last
		}
		if sameMain && next.Source == "ocr" && next.CanvasOnly &&
			(next.dockedSize == [2]int{} || r.last.dockedSize == [2]int{} || next.dockedSize == r.last.dockedSize) {
			if next.dockedSize != [2]int{} {
				r.last.dockedSize = next.dockedSize
			}
			r.confirmedAt = now
			return r.last
		}
		// Zoom and recognition quality can change size evidence independently
		// of project identity. Do not restart a confirmed drawing on those changes.
		if next.Source == "ocr" && next.Name != "" && r.last.Name == next.Name &&
			r.last.PID == next.PID && r.last.HWND == next.HWND && r.last.Source == "ocr" {
			r.last.dockedSize = next.dockedSize
		}
		// A new OCR canvas needs two consecutive foreground polls on the same
		// Paint process and window. Never show the previous tab while waiting.
		if next.Source == "ocr" && next.HasCanvas() && next != r.last && next != pending {
			r.pending = next
			r.confirmedAt = now
			r.last = Selection{}
			return Selection{}
		}
		r.last = next
		r.confirmedAt = now
	case s.Focus == monitor.FocusOther:
		r.last = r.background(s.Windows)
	default:
		// During a focus transition Windows may briefly return no handle.
		// Keep the hint for revalidation, but don't report it on this sample.
		return Selection{}
	}
	return r.last
}

func (r *Resolver) focused(windows []monitor.Window) Selection {
	for _, w := range windows {
		if w.Foreground && w.Parent == 0 && !w.Minimized {
			doc := r.Detector.Detect(windows)
			if doc.Name != "" || doc.Workspace || doc.CanvasOnly {
				return Selection{Result: doc, PID: w.PID, HWND: w.HWND}
			}
			break
		}
	}
	return Selection{}
}

func (r *Resolver) background(windows []monitor.Window) Selection {
	var docked Selection
	hasFloating := false
	for _, w := range windows {
		if w.Parent != 0 || w.HWND == 0 {
			continue
		}
		same := w.PID == r.last.PID && w.HWND == r.last.HWND
		switch w.ClassName {
		case canvasClass:
			doc := parseCaption(w.Title)
			if doc.Name != "" {
				hasFloating = true
				if same && r.last.Source == "caption" && doc.Name == r.last.Name {
					return Selection{Result: doc, PID: w.PID, HWND: w.HWND}
				}
			}
		case mainClass:
			// Docked tabs have a generic native caption. Only carry a
			// confirmed reading across a switch to another application.
			if same && r.last.Source == "ocr" && w.Title == "CLIP STUDIO PAINT" {
				docked = r.last
			}
		}
	}
	if hasFloating && !docked.HasCanvas() {
		// For example, at startup we can verify there is a canvas, but
		// cannot say which one was active before the watcher started.
		return Selection{Result: Result{CanvasOnly: true}}
	}
	return docked
}
