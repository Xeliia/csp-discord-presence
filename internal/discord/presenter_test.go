package discord

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Xeliia/csp-discord-presence/internal/document"
)

func TestPublicActivity(t *testing.T) {
	doc := document.Result{Name: "Private", Source: "caption", Width: 2160, Height: 3840}
	for _, tc := range []struct {
		p    Presenter
		d    document.Result
		want Activity
	}{
		{Presenter{}, document.Result{}, Activity{Details: "In Clip Studio Paint"}},
		{Presenter{}, doc, Activity{"Canvas open", "2160 × 3840 px"}},
		{Presenter{ShowName: true}, doc, Activity{"Canvas open · Private", "2160 × 3840 px"}},
		{Presenter{ShowName: true, Project: "Poster"}, doc, Activity{"Project · Poster", "2160 × 3840 px"}},
		{Presenter{Project: "Poster"}, document.Result{}, Activity{Details: "Project · Poster"}},
		{Presenter{Project: "Poster"}, document.Result{Workspace: true}, Activity{"Browsing Clip Studio", "No active canvas"}},
	} {
		if got := tc.p.Activity(tc.d); got != tc.want {
			t.Fatalf("got %+v want %+v", got, tc.want)
		}
	}
	doc.Name = strings.Repeat("猫", 100)
	got := Presenter{ShowName: true}.Activity(doc)
	if !utf8.ValidString(got.Details) || len(got.Details) > 128 || !strings.HasSuffix(got.Details, "…") {
		t.Fatal(got)
	}
}
