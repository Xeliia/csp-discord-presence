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

func TestDockedCanvasSticksAcrossTransientOCRAndBackground(t *testing.T) {
	main := monitor.Window{PID: 7, HWND: 42, Foreground: true, ClassName: mainClass, Title: "CLIP STUDIO PAINT"}
	const canvasMeta = "(2160 x 3840px 600dpi 33.3%) - CLIP STUDIO PAINT PRO"
	const otherSizeMeta = "(1000 x 1000px 600dpi 33.3%) - CLIP STUDIO PAINT PRO"
	const namedCanvas = "new-year-2027(20-12-26) " + canvasMeta
	const otherCanvas = "other-art " + otherSizeMeta
	ocr := ""
	r := Resolver{Detector: WindowDetector{ReadTitle: func(monitor.Window) string { return ocr }}}
	now := time.Now()
	poll := func(sec int, focus monitor.Focus, running bool, wins ...monitor.Window) Selection {
		t.Helper()
		return r.resolveAt(monitor.Snapshot{Running: running, Focus: focus, Windows: wins}, now.Add(time.Duration(sec)*time.Second))
	}

	// Confirm initial docked canvas with 2 polls.
	ocr = namedCanvas + "\n" + namedCanvas
	if got := poll(0, monitor.FocusPaint, true, main); got.HasCanvas() {
		t.Fatalf("expected pending first read, got %+v", got)
	}
	got := poll(2, monitor.FocusPaint, true, main)
	if got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("expected confirmed canvas, got %+v", got)
	}
	if w, h := got.Dimensions(true); w != 2160 || h != 3840 {
		t.Fatalf("expected 2160x3840, got %dx%d", w, h)
	}

	// 1. Empty OCR on the same foreground main window keeps the canvas sticky.
	ocr = ""
	if got := poll(4, monitor.FocusPaint, true, main); got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("empty OCR cleared sticky canvas: %+v", got)
	}

	// 2a. Nameless CanvasOnly with unknown size stays sticky.
	ocr = "(2160 x 3840px 600dpi 33.3%) - CLIP STUDIO PAINT PRO\nx 384Opx 600dpi 33.3%) - CLIP STUDIO PAINT PRO"
	if got := poll(6, monitor.FocusPaint, true, main); got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("nameless unknown-size CanvasOnly cleared sticky canvas: %+v", got)
	}
	if w, h := got.Dimensions(true); w != 2160 || h != 3840 {
		t.Fatalf("expected sticky dimensions preserved, got %dx%d", w, h)
	}

	// 2b. Nameless CanvasOnly with matching verified size stays sticky.
	ocr = canvasMeta + "\n" + canvasMeta
	if got := poll(8, monitor.FocusPaint, true, main); got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("nameless matching-size CanvasOnly cleared sticky canvas: %+v", got)
	}

	// 3. Background polling every 2s for 60s (> pendingLifetime 30s), then back to Paint.
	bgMain := main
	bgMain.Foreground = false
	for sec := 10; sec <= 70; sec += 2 {
		if got := poll(sec, monitor.FocusOther, true, bgMain); got.Name != "new-year-2027(20-12-26)" {
			t.Fatalf("background at %ds dropped canvas: %+v", sec, got)
		}
	}
	ocr = namedCanvas + "\n" + namedCanvas
	if got := poll(72, monitor.FocusPaint, true, main); got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("returning from 60s background dropped sticky canvas immediately: %+v", got)
	}

	// 2c. Nameless CanvasOnly with contradicting verified size breaks stickiness.
	ocr = otherSizeMeta + "\n" + otherSizeMeta
	if got := poll(74, monitor.FocusPaint, true, main); got.HasCanvas() {
		t.Fatalf("contradicting CanvasOnly size should start pending switch, got %+v", got)
	}
	if got := poll(76, monitor.FocusPaint, true, main); !got.CanvasOnly || got.Name != "" {
		t.Fatalf("contradicting CanvasOnly size should switch to nameless canvas, got %+v", got)
	}

	// Re-confirm, then verify explicit Workspace clears.
	ocr = namedCanvas + "\n" + namedCanvas
	poll(78, monitor.FocusPaint, true, main)
	if got := poll(80, monitor.FocusPaint, true, main); got.Name != "new-year-2027(20-12-26)" {
		t.Fatalf("re-confirm failed: %+v", got)
	}
	ocr = strings.Repeat(workspace+"\n", 3)
	if got := poll(82, monitor.FocusPaint, true, main); !got.Workspace || got.HasCanvas() {
		t.Fatalf("workspace should clear sticky canvas: %+v", got)
	}

	// Re-confirm, then verify #32770 dialog focus clears.
	ocr = namedCanvas + "\n" + namedCanvas
	poll(84, monitor.FocusPaint, true, main)
	poll(86, monitor.FocusPaint, true, main)
	if got := poll(88, monitor.FocusPaint, true, monitor.Window{ClassName: "#32770", PID: 7, HWND: 60, Foreground: true, Title: "Save"}); got.HasCanvas() {
		t.Fatalf("dialog should clear sticky canvas: %+v", got)
	}

	// Re-confirm, then verify switching to a different confirmed canvas name works.
	ocr = namedCanvas + "\n" + namedCanvas
	poll(90, monitor.FocusPaint, true, main)
	poll(92, monitor.FocusPaint, true, main)
	ocr = otherCanvas + "\n" + otherCanvas
	if got := poll(94, monitor.FocusPaint, true, main); got.HasCanvas() {
		t.Fatalf("expected pending state during named switch, got %+v", got)
	}
	if got := poll(96, monitor.FocusPaint, true, main); got.Name != "other-art" {
		t.Fatalf("expected switched canvas name, got %+v", got)
	}

	// Verify Paint exit clears.
	if got := poll(98, monitor.FocusOther, false); got.HasCanvas() {
		t.Fatalf("Paint exit should clear sticky canvas: %+v", got)
	}
}
