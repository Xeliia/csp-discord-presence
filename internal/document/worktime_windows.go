package document

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

// Only the user-selected line is eligible. Never search the Paint window.
const rowWidth, rowHeight = 176, 19

var getPixel = gdi32.NewProc("GetPixel")

// WorkRegion is local to one window layout. It contains no time, image,
// document name or screen coordinates.
type WorkRegion struct {
	X, Y, Width, Height int
	Left, Top, Gap      int
	Guard, Label        [32]byte
}

func (a WorkRegion) valid() bool {
	return a.Width >= 320 && a.Height >= 100 && a.Width <= 65535 && a.Height <= 65535 &&
		a.X >= 0 && a.Y >= 0 && a.X <= a.Width-rowWidth && a.Y <= a.Height-rowHeight &&
		a.Left >= 1 && a.Left <= 16 && a.Top >= 0 && a.Top < rowHeight-2 &&
		a.Gap >= 44 && a.Gap <= 110 && a.Guard != [32]byte{} && a.Label != [32]byte{}
}

type WorkReader struct {
	path    string
	mu      sync.RWMutex
	region  WorkRegion
	enabled bool

	// Only the polling goroutine uses the recognition cache and scratch buffers.
	last     [32]byte
	value    WorkTime
	next     time.Time
	rawBuf   []byte
	checkBuf []byte
}

func OpenWorkReader(path string) *WorkReader {
	r := &WorkReader{path: path}
	b, err := os.ReadFile(path)
	if !os.IsNotExist(err) {
		r.enabled = true
		if err != nil || json.Unmarshal(b, &r.region) != nil || !r.region.valid() {
			r.region = WorkRegion{}
		}
	}
	return r
}

func (r *WorkReader) current() (WorkRegion, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.region, r.enabled
}

func (r *WorkReader) Enabled() bool {
	_, enabled := r.current()
	return enabled
}

func (r *WorkReader) Save(a WorkRegion) error {
	if !a.valid() {
		return errors.New("invalid Work time location")
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.WriteFile(r.path, data, 0600); err != nil {
		return err
	}
	r.mu.Lock()
	r.region, r.enabled = a, true
	r.mu.Unlock()
	return nil
}

func (r *WorkReader) Forget() error {
	if err := os.Remove(r.path); err != nil && !os.IsNotExist(err) {
		return err
	}
	r.mu.Lock()
	r.region, r.enabled = WorkRegion{}, false
	r.mu.Unlock()
	return nil
}

func workWindow(w monitor.Window) bool {
	return w.Foreground && w.Parent == 0 && !w.Minimized && w.ClassName == mainClass && w.Title == "CLIP STUDIO PAINT"
}

// Locate the W and the wide, empty gutter separating label and digits.
// The pointer may have landed anywhere on the first letter.
func (a *WorkRegion) locate(raw []byte) bool {
	gray := func(x, y int) int {
		i := 4 * (y*rowWidth + x)
		return (int(raw[i]) + 2*int(raw[i+1]) + int(raw[i+2])) / 4
	}
	bg := gray(rowWidth-1, rowHeight/2)
	var ink [rowWidth]int
	for x := range rowWidth {
		for y := range rowHeight {
			v := gray(x, y) - bg
			if v > 50 || v < -50 {
				ink[x]++
			}
		}
	}
	left := 12
	for left > 0 && ink[left-1] > 0 && ink[left-1] < rowHeight-1 {
		left--
	}
	for left < 17 && (ink[left] == 0 || ink[left] >= rowHeight-1) {
		left++
	}
	if left < 1 || left > 16 {
		return false
	}
	a.Left = left
	a.Top = rowHeight
	for x := left; x < left+8; x++ {
		for y := 0; y < a.Top; y++ {
			if v := gray(x, y) - bg; v > 50 || v < -50 {
				a.Top = y
			}
		}
	}
	if a.Top >= rowHeight-2 {
		return false
	}
	start := 44
	for x := start; x <= 110; x++ {
		if ink[x] == 0 {
			continue
		}
		if x-start >= 12 {
			a.Gap = start
			return true
		}
		start = x + 1
	}
	return false
}

// Check individual pixels on the W before copying any row. A different
// palette, moved panel or covered label must fail closed.
func (a WorkRegion) guard(rgb func(x, y int) uint32) [32]byte {
	var samples []byte
	for _, dx := range []int{-1, 0, 1, 3, 5, 8} {
		for _, dy := range []int{0, 2} {
			v := rgb(a.Left+dx, a.Top+dy)
			if v == 0xffffffff {
				return [32]byte{}
			}
			samples = append(samples, byte(v), byte(v>>8), byte(v>>16))
		}
	}
	return sha256.Sum256(samples)
}

func (a WorkRegion) label(raw []byte) [32]byte {
	h := sha256.New()
	for y := range rowHeight {
		h.Write(raw[4*(y*rowWidth+a.Left) : 4*(y*rowWidth+a.Gap)])
	}
	return [32]byte(h.Sum(nil))
}

func (a WorkRegion) read(w monitor.Window, setup bool) []byte {
	return a.readInto(nil, w, setup)
}

func (a WorkRegion) readInto(buf []byte, w monitor.Window, setup bool) []byte {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rect, ok := bounds(w)
	if !ok || !workWindow(w) || int(rect.Right-rect.Left) != a.Width || int(rect.Bottom-rect.Top) != a.Height ||
		a.X < 0 || a.Y < 0 || a.X+rowWidth > a.Width || a.Y+rowHeight > a.Height {
		return nil
	}
	x, y := int(rect.Left)+a.X, int(rect.Top)+a.Y
	for _, dx := range []int{0, 12, 60, 95, 130, rowWidth - 1} {
		for _, dy := range []int{0, rowHeight / 2, rowHeight - 1} {
			owner, _, _ := windowAt.Call(uintptr(uint32(x+dx)) | uintptr(uint32(y+dy))<<32)
			if owner != w.HWND {
				return nil
			}
		}
	}
	dc, _, _ := getDC.Call(w.HWND)
	if dc == 0 {
		return nil
	}
	rgb := func(dx, dy int) uint32 {
		c, _, _ := getPixel.Call(dc, uintptr(a.X+dx), uintptr(a.Y+dy))
		return uint32(c)
	}
	var matches bool
	if setup {
		// Reject a misplaced pointer before copying the selected strip.
		// Expect the palette's flat gutter and ink near the selected W.
		bg := rgb(rowWidth-1, 9)
		if bg != 0xffffffff && rgb(68, 9) == bg && rgb(72, 7) == bg && rgb(72, 11) == bg {
			for dx := 8; dx <= 16; dx++ {
				if v := rgb(dx, 9); v != bg && v != 0xffffffff {
					matches = true
					break
				}
			}
		}
	} else {
		matches = a.guard(rgb) == a.Guard
	}
	releaseDC.Call(w.HWND, dc)
	if !matches {
		return nil
	}
	if current, ok := bounds(w); !ok || current != rect {
		return nil
	}
	raw, _, _ := readWindowStripInto(buf, w, rect, x, y, rowWidth, rowHeight)
	if len(raw) == 0 || !setup && a.label(raw) != a.Label {
		return nil
	}
	return raw
}

// Shrink only the blank gutter so Windows keeps the label with its value.
func (a WorkRegion) recognize(raw []byte) WorkTime {
	right := a.Gap
	for right < rowWidth-1 {
		empty := true
		for y := range rowHeight {
			i := 4 * (y*rowWidth + right)
			bg := 4 * (y*rowWidth + rowWidth - 1)
			d := int(raw[i+1]) - int(raw[bg+1])
			if d > 30 || d < -30 {
				empty = false
				break
			}
		}
		if !empty {
			break
		}
		right++
	}
	if right-a.Gap < 10 || right >= rowWidth-1 {
		return WorkTime{Enabled: true}
	}
	width := 1 + a.Gap - a.Left + 8 + rowWidth - right
	small := make([]byte, 0, width*rowHeight*4)
	for y := range rowHeight {
		line := raw[y*rowWidth*4 : (y+1)*rowWidth*4]
		small = append(small, line[(rowWidth-1)*4:]...)
		small = append(small, line[a.Left*4:(a.Gap+8)*4]...)
		small = append(small, line[right*4:]...)
	}
	strip := enlarge(small, width, rowHeight)
	if len(strip) == 0 {
		return WorkTime{Enabled: true}
	}
	return parseWorkTime(recognize(strip))
}

// LocateWorkTime runs once after the user explicitly points to the W.
func LocateWorkTime(x, y int) (WorkRegion, WorkTime) {
	s, err := monitor.PaintWindows([]string{"CLIPStudioPaint.exe"})
	if err == nil && s.Focus == monitor.FocusPaint {
		for _, w := range s.Windows {
			if !workWindow(w) {
				continue
			}
			rect, ok := bounds(w)
			if !ok {
				break
			}
			a := WorkRegion{X: x - int(rect.Left) - 12, Y: y - int(rect.Top) - rowHeight/2, Width: int(rect.Right - rect.Left), Height: int(rect.Bottom - rect.Top)}
			raw := a.read(w, true)
			if len(raw) == 0 || !a.locate(raw) {
				break
			}
			a.Guard = a.guard(func(x, y int) uint32 {
				i := 4 * (y*rowWidth + x)
				return uint32(raw[i+2]) | uint32(raw[i+1])<<8 | uint32(raw[i])<<16
			})
			a.Label = a.label(raw)
			if !a.valid() {
				break
			}
			v := a.recognize(raw)
			if v.Known && sha256.Sum256(a.read(w, false)) == sha256.Sum256(raw) {
				return a, v
			}
		}
	}
	return WorkRegion{}, WorkTime{}
}

// Read is called only for a confirmed foreground canvas. Check the title
// again after the slow OCR pass to prevent attaching a new tab's time to it.
func (r *WorkReader) Read(w monitor.Window, title *TitleReader) WorkTime {
	a, enabled := r.current()
	unknown := WorkTime{Enabled: enabled}
	if !enabled || !a.valid() || title == nil || !workWindow(w) {
		return unknown
	}
	raw := a.readInto(r.rawBuf, w, false)
	if len(raw) == 0 {
		return unknown
	}
	r.rawBuf = raw
	key := sha256.Sum256(raw)
	if key == r.last {
		return r.value
	}
	if time.Now().Before(r.next) {
		return unknown
	}
	r.next = time.Now().Add(10 * time.Second)
	v := a.recognize(raw)
	if !v.Known {
		return unknown
	}
	verify := a.readInto(r.checkBuf, w, false)
	if len(verify) > 0 {
		r.checkBuf = verify
	}
	if sha256.Sum256(verify) != key {
		return unknown
	}
	current, _, _ := readCaptionStripInto(r.checkBuf, w)
	if len(current) > 0 {
		r.checkBuf = current
	}
	if len(current) == 0 || sha256.Sum256(current) != title.last {
		return unknown
	}
	if latest, ok := r.current(); !ok || latest != a {
		return unknown
	}
	r.last, r.value = key, v
	return v
}
