package app

import (
	"errors"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

func TestLauncherObservation(t *testing.T) {
	snapshot := monitor.Snapshot{MainMenu: true, Focus: monitor.FocusOther}
	s := Sampler{Windows: func() (monitor.Snapshot, error) { return snapshot, nil }}
	// No idle reader or title detector should be needed for the launcher.
	for _, snapshot.Running = range []bool{false, true} {
		got, err := s.Observe()
		if err != nil || monitor.EvaluateState(got.Observation, DefaultIdleThreshold) != monitor.StateMainMenu || got.Canvas.HasCanvas() {
			t.Fatal(got, err)
		}
	}
}

func TestSamplerStateTransitions(t *testing.T) {
	const mainClass = "742DEA58-ED6B-4402-BC11-20DFC6D08040"
	const title = "CLIP STUDIO PAINT"
	const canvas = "Probe* (2160 x 3840px 600dpi 34.7%) - CLIP STUDIO PAINT PRO"
	const empty = "CLIP STUDIO PAINT PRO"
	w := monitor.Window{PID: 9, HWND: 42, ClassName: mainClass, Title: title, Foreground: true}
	snapshot := monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}}
	ocr := ""
	var idle time.Duration
	var idleErr error
	readerCalls, idleCalls := 0, 0
	workCalls := 0
	s := Sampler{
		Windows:   func() (monitor.Snapshot, error) { return snapshot, nil },
		Idle:      func() (time.Duration, error) { idleCalls++; return idle, idleErr },
		Documents: document.Resolver{Detector: document.WindowDetector{ReadTitle: func(monitor.Window) string { readerCalls++; return ocr }}},
		WorkTime: func(window monitor.Window) document.WorkTime {
			if window != w {
				t.Fatal("unexpected work time window")
			}
			workCalls++
			return document.WorkTime{Enabled: true, Known: true, Minutes: workCalls}
		},
	}
	check := func(want monitor.ActivityState) {
		t.Helper()
		got, err := s.Observe()
		if err != nil {
			t.Fatal(err)
		}
		if state := monitor.EvaluateState(got.Observation, DefaultIdleThreshold); state != want {
			t.Errorf("state %q, want %q, sample %+v", state, want, got)
		}
	}
	check(monitor.StateUnknown)
	ocr = empty + "\n" + empty + "\n" + empty
	check(monitor.StateCSPWorkspace)
	if idleCalls != 0 {
		t.Fatal("sampled idle without an active canvas")
	}
	ocr = canvas + "\n" + canvas
	check(monitor.StateUnknown)
	check(monitor.StateDrawing)
	idle = DefaultIdleThreshold
	check(monitor.StateIdle)
	snapshot.Focus = monitor.FocusOther
	snapshot.Windows[0].Foreground = false
	check(monitor.StateBackground)
	check(monitor.StateBackground)
	if readerCalls != 5 || idleCalls != 2 || workCalls != 2 {
		t.Fatal("sampled OCR or idle in background")
	}
	snapshot.Focus = monitor.FocusPaint
	snapshot.Windows[0].Foreground = true
	idle = 0
	check(monitor.StateDrawing)
	idleErr = errors.New("idle signal unavailable")
	check(monitor.StateUnknown)
	idleErr = nil
	ocr = ""
	check(monitor.StateDrawing)
	snapshot.Focus = monitor.FocusOther
	snapshot.Windows[0].Foreground = false
	check(monitor.StateBackground)
	snapshot.Focus = monitor.FocusPaint
	snapshot.Windows[0].Foreground = true
	ocr = empty + "\n" + empty + "\n" + empty
	check(monitor.StateCSPWorkspace)
	snapshot.Focus = monitor.FocusOther
	snapshot.Windows[0].Foreground = false
	check(monitor.StateCSPWorkspace)
	snapshot = monitor.Snapshot{}
	check(monitor.StateCSPClosed)
	if workCalls != 4 {
		t.Fatal("work time read outside a confirmed foreground canvas", workCalls)
	}
}
