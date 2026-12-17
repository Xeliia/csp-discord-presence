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
		{hidden, monitor.StateDrawing, Activity{Details: "Currently Drawing", State: "2160 × 3840 px", Start: start.Unix()}},
		{named, monitor.StateDrawing, Activity{Details: "Drawing: Private", State: "2160 × 3840 px", Start: start.Unix()}},
		{alias, monitor.StateDrawing, Activity{Details: "Drawing: Poster", State: "2160 × 3840 px", Start: start.Unix()}},
		{alias, monitor.StateMainMenu, Activity{Details: "In Main Menu", State: "Picking or creating a canvas"}},
		{hidden, monitor.StateIdle, Activity{Details: "Canvas open", State: "Idle / AFK"}},
		{named, monitor.StateIdle, Activity{Details: "Canvas: Private", State: "Idle / AFK"}},
		{alias, monitor.StateIdle, Activity{Details: "Canvas: Poster", State: "Idle / AFK"}},
		{hidden, monitor.StateBackground, Activity{Details: "Canvas open", State: "In background"}},
		{named, monitor.StateBackground, Activity{Details: "Canvas: Private", State: "In background"}},
		{alias, monitor.StateBackground, Activity{Details: "Canvas: Poster", State: "In background"}},
	} {
		if got := tc.p.Activity(tc.state, doc, start, new(time.Hour)); got != tc.want {
			t.Errorf("%s got %+v want %+v", tc.state, got, tc.want)
		}
	}

	doc.Name = strings.Repeat("猫", 100)
	doc.Source = "ocr"
	draw := named.Activity(monitor.StateDrawing, doc, time.Time{}, nil)
	if draw.State != "" || draw.Start != 0 {
		t.Fatal("invented dimensions or timer", draw)
	}
	for _, s := range []string{draw.Details, named.Activity(monitor.StateBackground, doc, start, nil).Details} {
		if !utf8.ValidString(s) || len(s) > 128 || !strings.HasSuffix(s, "…") {
			t.Fatal(s)
		}
	}
}

func TestShowProjectTime(t *testing.T) {
	p := Presenter{ShowProjectTime: true}
	doc := document.Result{Name: "Private", Source: "caption", Width: 32, Height: 16}
	start := time.Unix(1700000000, 0)
	got := p.Activity(monitor.StateDrawing, doc, start, new(83*time.Minute))
	if got != (Activity{Details: "Currently Drawing", State: "32 × 16 px · Tracked: 1h 23m", Start: start.Unix()}) {
		t.Fatal(got)
	}
	doc.Source = "ocr"
	if got := p.Activity(monitor.StateDrawing, doc, start, nil); got.State != "" {
		t.Fatal("untracked total", got)
	}
	for elapsed, want := range map[time.Duration]string{0: "Tracked: <1m", time.Second: "Tracked: <1m", 5 * time.Minute: "Tracked: 5m"} {
		if got := p.Activity(monitor.StateDrawing, doc, start, &elapsed); got.State != want {
			t.Fatal(got)
		}
	}
	for _, state := range []monitor.ActivityState{monitor.StateBackground, monitor.StateIdle, monitor.StateCSPWorkspace, monitor.StateUnknown, monitor.StateCSPClosed} {
		if got := p.Activity(state, doc, start, new(time.Hour)); strings.Contains(got.State, "Tracked") {
			t.Fatal(got)
		}
	}
}

func TestConfiguredImages(t *testing.T) {
	p := Presenter{HideDimensions: true, Logo: "logo", Workspace: "workspace"}
	doc := document.Result{Source: "caption", Width: 100, Height: 200}
	if got := p.Activity(monitor.StateDrawing, doc, time.Time{}, nil); got.State != "" || got.Image != "logo" {
		t.Fatal(got)
	}
	if got := p.Activity(monitor.StateCSPWorkspace, doc, time.Time{}, nil); got.Image != "workspace" {
		t.Fatal(got)
	}
	p.Workspace = ""
	if got := p.Activity(monitor.StateCSPWorkspace, doc, time.Time{}, nil); got.Image != "logo" {
		t.Fatal(got)
	}
}

func TestPaintTimeSharing(t *testing.T) {
	doc := document.Result{WorkTime: document.WorkTime{Enabled: true, Known: true, Minutes: 28*60 + 11}}
	start := time.Unix(1700000000, 0)
	p := Presenter{ShowProjectTime: true}
	for _, local := range []*time.Duration{nil, new(time.Second), new(42 * time.Hour)} {
		a := p.Activity(monitor.StateDrawing, doc, start, local)
		if a.State != "Work time: 28h 11m" || a.Start != start.Unix() {
			t.Fatal(a)
		}
	}
	for _, state := range []monitor.ActivityState{monitor.StateIdle, monitor.StateBackground, monitor.StateCSPClosed, monitor.StateMainMenu} {
		if got := p.Activity(state, doc, start, nil); strings.Contains(got.State, "28h") {
			t.Fatal(got)
		}
	}
	p.ShowProjectTime = false
	if got := p.Activity(monitor.StateDrawing, doc, start, nil); got.State != "" {
		t.Fatal("sharing disabled", got)
	}
	p.ShowProjectTime = true
	doc.WorkTime.Known = false
	if got := p.Activity(monitor.StateDrawing, doc, start, new(time.Minute)); got.State != "" {
		t.Fatal("fell back to local time", got)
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
