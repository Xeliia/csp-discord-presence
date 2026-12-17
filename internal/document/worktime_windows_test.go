package document

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkRegionChecksOnlyLabel(t *testing.T) {
	raw := make([]byte, rowWidth*rowHeight*4)
	set := func(x, y int) { i := 4 * (rowWidth*y + x); raw[i], raw[i+1], raw[i+2] = 255, 255, 255 }
	a := WorkRegion{X: 1200, Y: 390, Width: 1600, Height: 900}
	if a.locate(raw) {
		t.Fatal("empty strip")
	}
	for x := 8; x < 58; x++ {
		set(x, 4)
	}
	for x := 88; x < 135; x++ {
		set(x, 4)
	}
	if !a.locate(raw) || a.Left != 8 || a.Top != 4 || a.Gap != 58 {
		t.Fatal(a)
	}
	get := func(x, y int) uint32 { return uint32(raw[4*(rowWidth*y+x)]) }
	a.Guard, a.Label = a.guard(get), a.label(raw)
	if !a.valid() {
		t.Fatal("invalid selection")
	}
	set(92, 9)
	if a.guard(get) != a.Guard || a.label(raw) != a.Label {
		t.Fatal("time change invalidated the label")
	}
	set(13, 6)
	if a.guard(get) == a.Guard || a.label(raw) == a.Label {
		t.Fatal("label change undetected")
	}
	a.X = a.Width - rowWidth + 1
	if a.valid() {
		t.Fatal("out of bounds row")
	}
}

func TestWorkReaderLocalSetup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work-time.json")
	r := OpenWorkReader(path)
	if r.Enabled() {
		t.Fatal("must be opt-in")
	}
	a := WorkRegion{X: 100, Y: 80, Width: 1440, Height: 800, Left: 8, Top: 3, Gap: 58, Guard: [32]byte{1}, Label: [32]byte{2}}
	if err := r.Save(a); err != nil {
		t.Fatal(err)
	}
	r = OpenWorkReader(path)
	if got, ok := r.current(); !ok || got != a {
		t.Fatal("lost calibration")
	}
	if err := r.Save(WorkRegion{}); err == nil {
		t.Fatal("accepted invalid calibration")
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	r = OpenWorkReader(path)
	if got, ok := r.current(); !ok || got.valid() {
		t.Fatal("bad calibration must suppress time")
	}
	if err := r.Forget(); err != nil || r.Enabled() || OpenWorkReader(path).Enabled() {
		t.Fatal("forget", err)
	}
}
