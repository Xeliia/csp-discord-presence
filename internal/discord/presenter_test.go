package discord

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

func TestPublicActivity(t *testing.T) {
	doc := document.Result{Name: "Private", Source: "caption", Width: 2160, Height: 3840}
	hidden := Presenter{}
	named := Presenter{ShowName: true}
	alias := Presenter{ShowName: true, Project: "Poster"}
	start := time.Unix(1700000000, 0)
	for _, tc := range []struct {
		p     Presenter
		state monitor.ActivityState
		want  Activity
	}{
		{hidden, monitor.StateUnknown, Activity{Details: "In Clip Studio Paint"}},
		{named, monitor.StateUnknown, Activity{Details: "In Clip Studio Paint"}},
		{alias, monitor.StateUnknown, Activity{Details: "Project · Poster"}},
		{alias, monitor.StateCSPClosed, Activity{}},
		{alias, monitor.StateCSPWorkspace, Activity{Details: "Browsing Clip Studio", State: "No active canvas"}},
		{hidden, monitor.StateDrawing, Activity{"Currently Drawing", "2160 × 3840 px", start.Unix()}},
		{named, monitor.StateDrawing, Activity{"Drawing: Private", "2160 × 3840 px", start.Unix()}},
		{alias, monitor.StateDrawing, Activity{"Drawing: Poster", "2160 × 3840 px", start.Unix()}},
		{hidden, monitor.StateIdle, Activity{Details: "In Clip Studio Paint", State: "Idle / AFK"}},
		{named, monitor.StateIdle, Activity{Details: "Drawing: Private", State: "Idle / AFK"}},
		{alias, monitor.StateIdle, Activity{Details: "Drawing: Poster", State: "Idle / AFK"}},
		{hidden, monitor.StateBackground, Activity{Details: "In Clip Studio Paint", State: "Canvas open"}},
		{named, monitor.StateBackground, Activity{Details: "In Clip Studio Paint", State: "Canvas open · Private"}},
		{alias, monitor.StateBackground, Activity{Details: "In Clip Studio Paint", State: "Canvas open · Poster"}},
	} {
		if got := tc.p.Activity(tc.state, doc, start); got != tc.want {
			t.Errorf("%s got %+v want %+v", tc.state, got, tc.want)
		}
	}

	doc.Name = strings.Repeat("猫", 100)
	doc.Source = "ocr"
	draw := named.Activity(monitor.StateDrawing, doc, time.Time{})
	if draw.State != "" || draw.Start != 0 {
		t.Fatal("invented dimensions or timer", draw)
	}
	for _, s := range []string{draw.Details, named.Activity(monitor.StateBackground, doc, start).State} {
		if !utf8.ValidString(s) || len(s) > 128 || !strings.HasSuffix(s, "…") {
			t.Fatal(s)
		}
	}
}

func TestPresenterCooldown(t *testing.T) {
	p := Presenter{}
	now := time.Now()
	a := Activity{Details: "Currently Drawing", Start: 1700000000}
	p.Sent(now, a)
	if p.Due(now.Add(time.Minute), a) {
		t.Fatal("resent unchanged activity")
	}
	a.Start++
	if p.Due(now.Add(UpdateInterval-time.Millisecond), a) || !p.Due(now.Add(UpdateInterval), a) {
		t.Fatal("timer change should be sent exactly at cooldown")
	}
}
