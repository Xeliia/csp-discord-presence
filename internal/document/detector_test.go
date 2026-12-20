package document

import (
	"strings"
	"testing"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

const (
	unsaved   = "Illustration (2160 x 3840px 600dpi 23.1%)  - CLIP STUDIO PAINT"
	saved     = "Probe* (2160 x 3840px 600dpi 34.7%)  - CLIP STUDIO PAINT"
	workspace = "CLIP STUDIO PAINT PRO"
	ocr1      = "Probe* (2160 x 3UOpx 3417%) - CLIP STUDIO PAINT PRO"
	ocr2      = "Probe* (2160x3UOpx 600dpi34v7%) - CLIP STUDIO PAINT PRO"
)

func TestCaption(t *testing.T) {
	for _, tc := range []struct{ title, name string }{
		{unsaved, "Illustration"},
		{saved, "Probe"},
		{strings.Replace(saved, "*", "∗", 1), "Probe"},
		{strings.Replace(saved, "*", "＊", 1), "Probe"},
		{strings.Replace(saved, "Probe", `D:\private\試作 (A) - final`, 1), "試作 (A) - final"},
		{strings.Replace(saved, "Probe", "//host/share/Study", 1), "Study"},
		{"CLIP STUDIO PAINT", ""},
		{"Save", ""},
		{strings.Replace(saved, "2160", "0", 1), ""},
		{saved + " extra", ""},
		{strings.Replace(saved, "Probe", "bad\nlabel", 1), ""},
	} {
		got := parseCaption(tc.title)
		if got.Name != tc.name {
			t.Errorf("%q: got %+v", tc.title, got)
		}
		if tc.name != "" && (got.Width != 2160 || got.Height != 3840 || got.Source != "caption") {
			t.Errorf("incorrect metadata: %+v", got)
		}
	}
}

func TestUsesFocusedCanvasOnly(t *testing.T) {
	wins := []monitor.Window{
		{ClassName: canvasClass, Title: unsaved},
		{ClassName: canvasClass, Title: saved, Foreground: true},
		{ClassName: mainClass, Title: "CLIP STUDIO PAINT"},
	}
	d := WindowDetector{ReadTitle: func(monitor.Window) string { t.Fatal("unexpected OCR"); return "" }}
	if got := d.Detect(wins); got.Name != "Probe" {
		t.Fatal(got)
	}
	wins[0].Foreground, wins[1].Foreground = true, false
	if got := d.Detect(wins); got.Name != "Illustration" {
		t.Fatal(got)
	}
	wins[0].Foreground = false
	if got := d.Detect(wins); got != (Result{}) {
		t.Fatal("reused previous document", got)
	}
	for _, w := range []monitor.Window{
		{ClassName: "#32770", Title: saved, Foreground: true},
		{ClassName: mainClass, Title: "CLIP STUDIO PAINT", Foreground: true, Minimized: true},
		{ClassName: canvasClass, Title: saved, Foreground: true, Parent: 1},
	} {
		if got := d.Detect([]monitor.Window{w}); got != (Result{}) {
			t.Fatal(got)
		}
	}
}

func TestDockedCanvas(t *testing.T) {
	main := monitor.Window{ClassName: mainClass, Title: "CLIP STUDIO PAINT", Foreground: true}
	wins := []monitor.Window{main}
	var d WindowDetector
	if got := d.Detect(wins); got != (Result{}) {
		t.Fatal("generic caption is ambiguous")
	}
	read := ""
	d.ReadTitle = func(monitor.Window) string { return read }
	for _, s := range []string{ocr1, ocr1 + "\n" + strings.Replace(ocr2, "Probe", "Other", 1), workspace, "34.7%) - " + workspace, strings.Repeat("secret/path/"+ocr1+"\n", 3)} {
		read = s
		if got := d.Detect(wins); got != (Result{}) {
			t.Fatalf("accepted %q: %+v", s, got)
		}
	}
	read = ocr1 + "\r\n" + ocr2
	if got := d.Detect(wins); got != (Result{Name: "Probe", Source: "ocr"}) {
		t.Fatal(got)
	}
	for _, star := range []string{"∗", "＊"} {
		read = strings.ReplaceAll(ocr1+"\r\n"+ocr2, "*", star)
		if got := d.Detect(wins); got != (Result{Name: "Probe", Source: "ocr"}) {
			t.Fatalf("unicode star %q: got %+v", star, got)
		}
	}
	read = ocr1 + "\r\n" + ocr2
	read = strings.ReplaceAll(read, "Probe*", "Illustration")
	if got := d.Detect(wins); got.Name != "Illustration" {
		t.Fatal(got)
	}
	read = strings.Repeat(workspace+"\r\n", 3)
	if got := d.Detect(wins); !got.Workspace {
		t.Fatal(got)
	}
	if got := d.Detect(append(wins, monitor.Window{ClassName: canvasClass})); got.Workspace {
		t.Fatal("floating canvas still open")
	}
}

func TestRecognizedNameCorroboration(t *testing.T) {
	const full = "new-year-2027(20-12-26) (2160 x 3840px 600dpi 27.0%) - CLIP STUDIO PAINT PRO"
	const droppedHeight = "new-year-2027(20-12-26) (2160 x 600dpi 27.0%) - CLIP STUDIO PAINT PRO"
	const droppedDims = "new-year-2027(20-12-26) 600dpi 27.0%) - CLIP STUDIO PAINT PRO"
	const livePartial = "new-year-2027(20-12-26) (2160x 600dpi 33.3%) - CLIP STUDIO PAINT PRO"
	const liveCorrob = "new-year-2027(20-12-26) 600dpi 333%) - CLIP STUDIO PAINT PRO"
	const droppedPx = "new-year-2027(20-12-26) (2160 x 3840 600dpi 33.3%) - CLIP STUDIO PAINT PRO"

	for _, lines := range []string{
		full + "\n" + droppedHeight,
		full + "\n" + droppedDims,
		droppedHeight + "\n" + full,
		livePartial + "\n" + livePartial + "\n" + liveCorrob,
		droppedHeight + "\n" + droppedDims,
		droppedPx + "\n" + droppedPx,
	} {
		got := parseRecognized(lines)
		if got.Name != "new-year-2027(20-12-26)" || got.Source != "ocr" {
			t.Fatalf("expected corroborated name for %q, got %+v", lines, got)
		}
		if w, h := got.Dimensions(true); w != 0 || h != 0 {
			t.Fatalf("corroborated line must not supply unverified dimensions: %dx%d", w, h)
		}
	}
	// Corroborating lines alone (zero anchored lines) must still be rejected.
	if got := parseRecognized(droppedDims + "\n" + droppedDims); got != (Result{}) {
		t.Fatalf("expected rejection without any anchored match, got %+v", got)
	}
	// Nameless lines without px must not capture an unclosed dimension prefix as a filename.
	if got := parseRecognized(strings.Repeat("(3500 x 4500 600dpi 19.7%) - CLIP STUDIO PAINT PRO\n", 3)); got != (Result{}) {
		t.Fatalf("expected rejection for nameless line without px, got %+v", got)
	}
	// Conflicting name on a corroborating line must suppress name confirmation.
	conflict := full + "\n" + strings.Replace(droppedHeight, "new-year-2027", "other-canvas", 1)
	if got := parseRecognized(conflict); got.Name != "" {
		t.Fatalf("expected conflict to suppress name, got %+v", got)
	}
}

func TestDockedTitleWithoutReliableName(t *testing.T) {
	const meta = "(3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO"
	const misread = "13500 x 4SOOpx 6D0dpi 19.7%) - CLIP STUDIO PAINT PRO"
	for _, lines := range []string{
		meta + "\n" + misread,
		"x 4SDOpx 6D0dpi 19.7%) - CLIP STUDIO PAINT PRO\n" + misread,
		"Study " + meta + "\n" + meta,
		"A " + meta + "\nB " + meta + "\nA " + meta,
	} {
		if got := parseRecognized(lines); !got.CanvasOnly || got.Name != "" || got.Source != "ocr" || got.Width != 0 || got.Height != 0 {
			t.Fatal("expected canvas without name or dimensions", got)
		}
	}
	for _, bad := range []string{meta, meta + "\n" + workspace, "19.7%) - " + workspace + "\n" + meta,
		strings.Repeat(strings.Replace(meta, "px", "", 1)+"\n", 3),
		strings.Repeat(strings.Replace(meta, "PAINT", "OTHER", 1)+"\n", 3)} {
		if got := parseRecognized(bad); got != (Result{}) {
			t.Fatal("insufficient evidence", got)
		}
	}
}

func TestCrossCheckedDimensions(t *testing.T) {
	const line = "Study (A)* (3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO"
	const compact = "Study (A)* (3500×4500px600dpi19,7%) - CLIP STUDIO PAINT PRO"
	for _, tc := range []struct {
		lines string
		w, h  int
	}{
		{line + "\n" + compact, 3500, 4500},
		{line + "\n" + line + "\n" + strings.Replace(line, "4500", "4508", 1), 0, 0},
		{line + "\n" + line + "\n" + strings.Replace(line, "3500", "8500", 1), 0, 0},
		{line + "\n" + strings.Replace(line, "4500", "45OO", 1), 0, 0},
		{line + "\n" + strings.Replace(line, "(3500", "13500", 1), 0, 0},
		{line + "\n" + strings.Replace(line, "600dpi", "6OOdpi", 1), 0, 0},
		{strings.Repeat("(3500 x 4500px 600dpi 19.7%) - CLIP STUDIO PAINT PRO\n", 2), 3500, 4500},
		{strings.Repeat(strings.Replace(line, "3500", "0", 1)+"\n", 3), 0, 0},
	} {
		doc := parseRecognized(tc.lines)
		if w, h := doc.Dimensions(true); w != tc.w || h != tc.h {
			t.Errorf("lines %q: got %dx%d", tc.lines, w, h)
		}
		if w, h := doc.Dimensions(false); w != 0 || h != 0 || doc.Width != 0 || doc.Height != 0 {
			t.Error("OCR entered native or default dimensions")
		}
	}
}

func TestCaptionBand(t *testing.T) {
	for _, height := range []int{18, 24, 30, 36, 42} {
		_, top, _, h, ok := captionBand(-1920, -8, 0, func(x, y int) bool { return y >= 0 && y < height })
		if !ok || top < 0 || top+h > height {
			t.Fatal("unsafe scaled title strip", height, top, h)
		}
	}
	// A restored desktop with an eight-pixel invisible resize border.
	hit := func(x, y int) bool { return y >= 0 && y < 24 }
	x, y, w, h, ok := captionBand(-8, -8, 1928, hit)
	if !ok || x < 0 || y < 0 || y+h > 24 || x+w > 1920 || h == 0 {
		t.Fatal(x, y, w, h, ok)
	}
	for _, blocked := range []func(int, int) bool{
		func(x, y int) bool { return false },
		func(x, y int) bool { return true },
		func(x, y int) bool { return hit(x, y) && !(x >= 200 && x <= 300) },
		func(x, y int) bool { return y > 30 && y < 50 },
	} {
		if _, _, _, _, ok := captionBand(-8, -8, 1928, blocked); ok {
			t.Fatal("accepted unsafe title region")
		}
	}
}

func TestLocalizedTitles(t *testing.T) {
	for _, name := range []string{"海の絵", "봄", "Café", "Лес", "لوحة"} {
		doc := parseCaption(name + "* (1234 × 4321 px 300,0 dpi 12,5%) — CLIP STUDIO PAINT EX")
		if doc.Name != name || doc.Width != 1234 || doc.Height != 4321 {
			t.Fatal(doc)
		}
		ocr := parseRecognized(strings.ReplaceAll(ocr1+"\n"+ocr2, "Probe", name))
		if ocr.Name != name || ocr.Width != 0 || ocr.Height != 0 {
			t.Fatal(ocr)
		}
	}
}

func TestValidLabel(t *testing.T) {
	for _, s := range []string{"", "  ", "name\nother", `C:\private\file`, "foo/bar", "\u202Ename"} {
		if ValidLabel(s) {
			t.Errorf("accepted %q", s)
		}
	}
	if !ValidLabel("海 · sketch 1") {
		t.Fatal("rejected a valid project label")
	}
}
