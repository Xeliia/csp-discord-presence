package document

import "github.com/Xeliia/csp-discord-presence/internal/monitor"

// Selection identifies the Paint window where a document was last confirmed.
// A display name alone cannot distinguish two separate floating canvases.
type Selection struct {
	Result
	PID     uint32
	HWND    uintptr
	unnamed bool
}

func (s Selection) HasCanvas() bool {
	return s.Name != "" || s.unnamed
}

// Resolver follows a known canvas into the background without running OCR
// there. Never select a document by enumeration order.
type Resolver struct {
	Detector Detector
	last     Selection
}

func (r *Resolver) Resolve(s monitor.Snapshot) Selection {
	switch {
	case !s.Running:
		r.last = Selection{}
	case s.Focus == monitor.FocusPaint:
		r.last = r.focused(s.Windows)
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
			if doc.Name != "" || doc.Workspace {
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
	if hasFloating && docked.Name == "" {
		// For example, at startup we can verify there is a canvas, but
		// cannot say which one was active before the watcher started.
		return Selection{unnamed: true}
	}
	return docked
}
