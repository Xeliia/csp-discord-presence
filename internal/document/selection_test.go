package document

import (
	"strings"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

func TestBackgroundRequiresKnownWindowForName(t *testing.T) {
	r := Resolver{Detector: WindowDetector{}}
	a := monitor.Window{HWND: 11, PID: 7, ClassName: canvasClass, Title: unsaved}
	b := monitor.Window{HWND: 12, PID: 7, ClassName: canvasClass, Title: saved}
	check := func(focus monitor.Focus, open bool, want string, wins ...monitor.Window) {
		t.Helper()
		doc := r.Resolve(monitor.Snapshot{Running: true, Focus: focus, Windows: wins})
		if doc.HasCanvas() != open || doc.Name != want || doc.Workspace {
			t.Fatalf("got %+v, want open=%t name=%q", doc, open, want)
		}
	}
	check(monitor.FocusOther, true, "", a, b)
	b.Foreground = true
	check(monitor.FocusPaint, true, "Probe", a, b)
	b.Foreground = false
	b.Minimized = true
	check(monitor.FocusUnknown, false, "")
	check(monitor.FocusOther, true, "Probe", a, b)
	b.Title = strings.Replace(b.Title, "34.7%", "40%", 1)
	check(monitor.FocusOther, true, "Probe", b, a)
	b.PID++
	check(monitor.FocusOther, true, "", a, b)
	b.Minimized = false
	b.Foreground = true
	check(monitor.FocusPaint, true, "Probe", a, b)
	b.Foreground = false
	b.HWND++
	check(monitor.FocusOther, true, "", b)
	check(monitor.FocusOther, false, "")
}

func TestDockedReadingInvalidation(t *testing.T) {
	main := monitor.Window{PID: 7, HWND: 42, ClassName: mainClass, Title: "CLIP STUDIO PAINT"}
	ocr := ocr1 + "\n" + ocr2
	calls := 0
	r := Resolver{Detector: WindowDetector{ReadTitle: func(monitor.Window) string { calls++; return ocr }}}
	focus := func(w monitor.Window) {
		t.Helper()
		w.Foreground = true
		r.Resolve(monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}})
		r.Resolve(monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}})
	}
	background := func(wins ...monitor.Window) Selection {
		t.Helper()
		before := calls
		doc := r.Resolve(monitor.Snapshot{Running: true, Focus: monitor.FocusOther, Windows: wins})
		if calls != before {
			t.Fatal("ran OCR without focus")
		}
		return doc
	}
	focus(main)
	if got := background(main); got.Name != "Probe" {
		t.Fatal(got)
	}
	focus(monitor.Window{ClassName: "#32770", PID: 7, HWND: 60, Title: "Save"})
	if got := background(main); got.HasCanvas() {
		t.Fatal("stale selection after dialog", got)
	}
	focus(main)
	r.Resolve(monitor.Snapshot{})
	if got := background(main); got.HasCanvas() {
		t.Fatal("stale selection after exit", got)
	}
	focus(main)
	other := main
	other.PID++
	if got := background(other); got.HasCanvas() {
		t.Fatal("stale selection from different process", got)
	}
	ocr = strings.Repeat(workspace+"\n", 3)
	focus(main)
	if got := background(main); !got.Workspace {
		t.Fatal(got)
	}
	if got := background(main, monitor.Window{HWND: 43, PID: 7, ClassName: canvasClass, Title: saved}); got.Workspace || !got.HasCanvas() || got.Name != "" {
		t.Fatal("new floating canvas contradicted workspace", got)
	}
}

func TestSizeConfidenceDoesNotInterruptNamedCanvas(t *testing.T) {
	w := monitor.Window{PID: 1, HWND: 2, Foreground: true, ClassName: mainClass, Title: "CLIP STUDIO PAINT"}
	s := monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}}
	read := saved + "\n" + saved
	r := Resolver{Detector: WindowDetector{ReadTitle: func(monitor.Window) string { return read }}}
	if r.Resolve(s).HasCanvas() {
		t.Fatal("first reading was premature")
	}
	doc := r.Resolve(s)
	if w, h := doc.Dimensions(true); w != 2160 || h != 3840 {
		t.Fatal("missing agreed size")
	}
	read += "\n" + strings.Replace(saved, "3840", "3848", 1)
	doc = r.Resolve(s)
	if w, h := doc.Dimensions(true); w != 0 || h != 0 || doc.Name != "Probe" || r.Pending() {
		t.Fatal("conflict should suppress size only")
	}
}

func TestDockedAgreementAndExpiry(t *testing.T) {
	w := monitor.Window{PID: 1, HWND: 2, Foreground: true, ClassName: mainClass, Title: "CLIP STUDIO PAINT"}
	s := monitor.Snapshot{Running: true, Focus: monitor.FocusPaint, Windows: []monitor.Window{w}}
	var name string
	r := Resolver{Detector: WindowDetector{ReadTitle: func(monitor.Window) string {
		return strings.ReplaceAll(ocr1+"\n"+ocr2, "Probe", name)
	}}}
	now := time.Now()
	check := func(sec int, read, want string) {
		t.Helper()
		name = read
		got := r.resolveAt(s, now.Add(time.Duration(sec)*time.Second))
		if got.Name != want || got.HasCanvas() != (want != "") {
			t.Fatalf("at %ds got %+v, want %q", sec, got, want)
		}
	}
	check(0, "猫", "")
	check(2, "猫", "猫")
	check(4, "Wrong", "")
	check(6, "Poster", "")
	s.Windows[0].PID++
	check(8, "Poster", "")
	check(10, "Poster", "Poster")
	s.Focus = monitor.FocusOther
	check(120, "", "Poster")
	check(1809, "", "Poster")
	check(1810, "", "")
	s.Focus = monitor.FocusPaint
	check(1812, "Poster", "")
	s.Focus = monitor.FocusUnknown
	check(1813, "", "")
	s.Focus = monitor.FocusPaint
	check(1814, "Poster", "")
	check(1816, "Poster", "Poster")
	check(1900, "Poster", "")
}
