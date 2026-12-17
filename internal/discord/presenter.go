package discord

import (
	"fmt"
	"unicode/utf8"

	"github.com/Xeliia/csp-discord-presence/internal/document"
)

// Activity contains only fields intended for Discord, never raw window titles.
type Activity struct {
	Details string
	State   string
}

type Presenter struct {
	Project  string
	ShowName bool
}

func (p Presenter) Activity(doc document.Result) Activity {
	a := Activity{Details: "In Clip Studio Paint"}
	if doc.Workspace {
		return Activity{Details: "Browsing Clip Studio", State: "No active canvas"}
	}
	if doc.Name != "" {
		a.Details = "Canvas open"
		if p.ShowName {
			a.Details = limit("Canvas open · " + doc.Name)
		}
		if doc.Width > 0 && doc.Height > 0 && doc.Source == "caption" {
			a.State = fmt.Sprintf("%d × %d px", doc.Width, doc.Height)
		}
	}
	if p.Project != "" {
		a.Details = limit("Project · " + p.Project)
	}
	return a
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
