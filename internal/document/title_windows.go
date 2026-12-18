package document

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"io"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"golang.org/x/sys/windows"
)

//go:embed ocr.ps1
var ocrScript string

// TitleReader is used only when explicitly enabled. It holds the last text
// and a digest, plus reusable GDI pixel scratch buffers across polls.
type TitleReader struct {
	last     [32]byte
	text     string
	next     time.Time
	failed   [32]byte
	retryAt  time.Time
	backoff  time.Duration
	rawBuf   []byte
	checkBuf []byte
}

// Keep transient failures retryable without repeatedly spawning the helper
// for an unchanged, unreadable strip. A different strip has its own budget.
func (r *TitleReader) allow(key [32]byte, now time.Time) bool {
	if now.Before(r.next) || (key == r.failed && now.Before(r.retryAt)) {
		return false
	}
	r.next = now.Add(5 * time.Second)
	if key != r.failed {
		r.backoff = 0
	}
	r.failed = key
	r.backoff = min(time.Minute, max(5*time.Second, r.backoff*2))
	r.retryAt = now.Add(r.backoff)
	return true
}

func (r *TitleReader) Read(w monitor.Window) string {
	if w.ClassName != mainClass || w.Parent != 0 || !w.Foreground || w.Minimized {
		return ""
	}
	raw, width, height := readCaptionStripInto(r.rawBuf, w)
	if len(raw) == 0 {
		return ""
	}
	r.rawBuf = raw
	key := sha256.Sum256(raw)
	if key == r.last {
		return r.text
	}
	if !r.allow(key, time.Now()) {
		return ""
	}
	strip := enlarge(raw, width, height)
	if len(strip) == 0 {
		return ""
	}
	text := recognize(strip)
	if text == "" {
		return ""
	}
	// Focus or tab may have changed during OCR.
	current, cw, ch := readCaptionStripInto(r.checkBuf, w)
	if len(current) > 0 {
		r.checkBuf = current
	}
	if cw != width || ch != height || sha256.Sum256(current) != key {
		return ""
	}
	// A transient OCR failure must not poison the cache until the tab changes.
	if doc := parseRecognized(text); doc == (Result{}) {
		return text
	}
	r.last = key
	r.text = text
	r.backoff = 0
	r.retryAt = time.Time{}
	return r.text
}

const ocrWorkerIdleTimeout = 45 * time.Second

type ocrWorkerState struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    io.ReadCloser
	idleTimer *time.Timer
	gen       uint64
}

var sharedOCR ocrWorkerState

// CloseOCRWorker shuts down any idle persistent PowerShell OCR helper.
func CloseOCRWorker() {
	sharedOCR.mu.Lock()
	defer sharedOCR.mu.Unlock()
	sharedOCR.closeLocked()
}

func (w *ocrWorkerState) closeIfGen(gen uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cmd != nil && w.gen == gen {
		w.closeLocked()
	}
}

func (w *ocrWorkerState) closeLocked() {
	if w.idleTimer != nil {
		w.idleTimer.Stop()
		w.idleTimer = nil
	}
	w.gen++
	if w.cmd == nil {
		return
	}
	cmd := w.cmd
	stdin := w.stdin
	stdout := w.stdout
	w.cmd = nil
	w.stdin = nil
	w.stdout = nil

	if stdin != nil {
		_ = stdin.Close()
	}
	killTimer := time.AfterFunc(500*time.Millisecond, func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})
	_ = cmd.Wait()
	killTimer.Stop()
	if stdout != nil {
		_ = stdout.Close()
	}
}

func (w *ocrWorkerState) ensureLocked() error {
	if w.cmd != nil {
		return nil
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	ps := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", ocrScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return err
	}
	w.cmd = cmd
	w.stdin = stdin
	w.stdout = stdout
	w.gen++
	return nil
}

func recognize(strip []byte) string {
	if len(strip) < 8 {
		return ""
	}
	sharedOCR.mu.Lock()
	defer sharedOCR.mu.Unlock()

	if sharedOCR.idleTimer != nil {
		sharedOCR.idleTimer.Stop()
	}
	if err := sharedOCR.ensureLocked(); err != nil {
		return ""
	}

	cmd := sharedOCR.cmd
	stdin := sharedOCR.stdin
	stdout := sharedOCR.stdout
	deadline := time.AfterFunc(4*time.Second, func() {
		_ = stdin.Close()
		_ = stdout.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	var outText string
	var callErr error
	if _, callErr = stdin.Write(strip); callErr == nil {
		var hdr [4]byte
		if _, callErr = io.ReadFull(stdout, hdr[:]); callErr == nil {
			n := int(int32(binary.LittleEndian.Uint32(hdr[:])))
			if n < 0 || n > 64*1024 {
				callErr = io.ErrUnexpectedEOF
			} else if n > 0 {
				buf := make([]byte, n)
				if _, callErr = io.ReadFull(stdout, buf); callErr == nil {
					outText = strings.TrimSpace(string(buf))
				}
			}
		}
	}

	if !deadline.Stop() || callErr != nil {
		sharedOCR.closeLocked()
		return ""
	}

	gen := sharedOCR.gen
	sharedOCR.idleTimer = time.AfterFunc(ocrWorkerIdleTimeout, func() {
		sharedOCR.closeIfGen(gen)
	})
	return outText
}

var (
	user32       = windows.NewLazySystemDLL("user32.dll")
	gdi32        = windows.NewLazySystemDLL("gdi32.dll")
	windowRect   = user32.NewProc("GetWindowRect")
	sendTimeout  = user32.NewProc("SendMessageTimeoutW")
	windowAt     = user32.NewProc("WindowFromPoint")
	getDC        = user32.NewProc("GetWindowDC")
	releaseDC    = user32.NewProc("ReleaseDC")
	createDC     = gdi32.NewProc("CreateCompatibleDC")
	deleteDC     = gdi32.NewProc("DeleteDC")
	createBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	selectObject = gdi32.NewProc("SelectObject")
	deleteObject = gdi32.NewProc("DeleteObject")
	bitBlt       = gdi32.NewProc("BitBlt")
	getDIBits    = gdi32.NewProc("GetDIBits")
)

// WM_NCHITTEST identifies the draggable caption even with Paint's custom
// chrome. Reject obscured pixels and any point in the canvas/client area.
func hit(hwnd uintptr, x, y int) bool {
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return false
	}
	owner, _, _ := windowAt.Call(uintptr(uint32(x)) | uintptr(uint32(y))<<32)
	if owner != hwnd {
		return false
	}
	var result uintptr
	point := uintptr(uint16(x)) | uintptr(uint16(y))<<16
	ok, _, _ := sendTimeout.Call(hwnd, 0x84, 0, point, 2, 25, uintptr(unsafe.Pointer(&result)))
	return ok != 0 && result == 2 // HTCAPTION
}

func bounds(w monitor.Window) (rect windows.Rect, ok bool) {
	h, p := monitor.ForegroundInfo()
	if h != w.HWND || p != w.PID {
		return rect, false
	}
	v, _, _ := windowRect.Call(h, uintptr(unsafe.Pointer(&rect)))
	return rect, v != 0 && rect.Right-rect.Left >= 320
}

// Read only the verified title band directly from the window DC. Never
// allocate a full-window bitmap, use the desktop DC or save pixels to disk.
func readCaptionStrip(w monitor.Window) ([]byte, int, int) {
	return readCaptionStripInto(nil, w)
}

func readCaptionStripInto(buf []byte, w monitor.Window) ([]byte, int, int) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rect, ok := bounds(w)
	if !ok {
		return nil, 0, 0
	}
	x, y, width, height, ok := captionBand(int(rect.Left), int(rect.Top), int(rect.Right), func(x, y int) bool { return hit(w.HWND, x, y) })
	if !ok {
		return nil, 0, 0
	}
	if current, ok := bounds(w); !ok || current != rect {
		return nil, 0, 0
	}
	return readWindowStripInto(buf, w, rect, x, y, width, height)
}

func readWindowStrip(w monitor.Window, rect windows.Rect, x, y, width, height int) ([]byte, int, int) {
	return readWindowStripInto(nil, w, rect, x, y, width, height)
}

func readWindowStripInto(buf []byte, w monitor.Window, rect windows.Rect, x, y, width, height int) ([]byte, int, int) {
	src, _, _ := getDC.Call(w.HWND)
	if src == 0 {
		return nil, 0, 0
	}
	defer releaseDC.Call(w.HWND, src)
	dst, _, _ := createDC.Call(src)
	if dst == 0 {
		return nil, 0, 0
	}
	defer deleteDC.Call(dst)
	bw, bh := uintptr(width), uintptr(height)
	bmp, _, _ := createBitmap.Call(src, bw, bh)
	if bmp == 0 {
		return nil, 0, 0
	}
	defer deleteObject.Call(bmp)
	old, _, _ := selectObject.Call(dst, bmp)
	if old == 0 {
		return nil, 0, 0
	}
	copied, _, _ := bitBlt.Call(dst, 0, 0, bw, bh, src, uintptr(x-int(rect.Left)), uintptr(y-int(rect.Top)), 0x00CC0020)
	selectObject.Call(dst, old)
	if copied == 0 {
		return nil, 0, 0
	}
	if current, ok := bounds(w); !ok || current != rect {
		return nil, 0, 0
	}

	// Top-down 32-bit BI_RGB bitmap.
	info := [10]uint32{40, uint32(width), uint32(-height), 32<<16 | 1}
	need := width * height * 4
	if cap(buf) < need {
		buf = make([]byte, need)
	} else {
		buf = buf[:need]
	}
	lines, _, _ := getDIBits.Call(dst, bmp, 0, bh, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&info)), 0)
	if lines != bh {
		return nil, 0, 0
	}
	return buf, width, height
}

// Windows OCR can discard an entire filename ending in ")*". Look for the
// isolated edit star before the gap leading to the size block. Require a
// short, raised glyph with a central stem, crossbar and two lower branches.
// Ambiguous shapes must leave the original strip alone.
func editStar(lo, hi, top, bottom int, ink func(int, int) bool) (int, int) {
	height := bottom - top
	start, end := 0, 0
	for x := lo; x < hi; {
		left := x
		y0, y1 := bottom, top
		for x < hi {
			blank := true
			for y := top; y < bottom; y++ {
				if ink(x, y) {
					y0, y1 = min(y0, y), max(y1, y+1)
					blank = false
				}
			}
			x++
			if blank {
				break
			}
		}
		right := x - 1
		w, h := right-left, y1-y0
		if left == lo || w < 3 || h < 3 || w > height*2/3 || h > height/2 || y1 > top+height/2 || hi-right < height*10 {
			continue
		}
		// Require a word gap on the right, not just a gap between letters.
		gap := true
		for col := right; col < right+max(2, height/4); col++ {
			for row := top; row < bottom; row++ {
				if ink(col, row) {
					gap = false
				}
			}
		}
		mid := left + w/2
		// An antialiased crossbar can be an even number of pixels wide.
		// Follow the raised stem on either center column down to the fork.
		if w%2 == 0 && !ink(mid, y0) {
			mid--
		}
		if !gap || !ink(mid, y0) || ink(left, y0) || ink(right-1, y0) {
			continue
		}
		bar, fork := false, false
		for y := y0 + 1; y < y1; y++ {
			if ink(left, y) && ink(right-1, y) && ink(mid, y) {
				bar = true
			}
			if bar && !ink(mid, y) && ink(mid-1, y) && ink(mid+1, y) {
				fork = true
			}
		}
		if fork {
			if end != 0 {
				return 0, 0
			}
			start, end = left, right
		}
	}
	return start, end
}

// Boost contrast on dark and light themes, with padding for edge glyphs.
func enlarge(raw []byte, width, height int) []byte {
	// Repeat the same strip at three text sizes for a single OCR pass.
	const pad = 20
	gray := func(i int) int { return (int(raw[i]) + 2*int(raw[i+1]) + int(raw[i+2])) / 4 }
	bg := gray((width-1)*4 + height/2*width*4)
	lo, hi := width, 0
	top, bottom := height, 0
	for i := 0; i < width*height; i++ {
		v := gray(i*4) - bg
		if v > 50 || v < -50 {
			lo = min(lo, i%width)
			hi = max(hi, i%width+1)
			top, bottom = min(top, i/width), max(bottom, i/width+1)
		}
	}
	if lo >= hi || lo == 0 || hi == width {
		return nil
	}
	left, right := editStar(lo, hi, top, bottom, func(x, y int) bool {
		d := gray((y*width+x)*4) - bg
		return d > 50 || d < -50
	})
	if right != 0 {
		for y := top; y < bottom; y++ {
			for x := left; x < right; x++ {
				i := (y*width + x) * 4
				raw[i], raw[i+1], raw[i+2] = byte(bg), byte(bg), byte(bg)
			}
		}
	}
	w, h := (hi-lo)*5+2*pad, height*12+pad*6
	buf := bytes.Repeat([]byte{255}, 8+w*h*4)
	binary.LittleEndian.PutUint32(buf, uint32(w))
	binary.LittleEndian.PutUint32(buf[4:], uint32(h))
	pos := pad

	for _, scale := range []int{3, 4, 5} {
		for y := 0; y < height*scale; y++ {
			for x := 0; x < (hi-lo)*scale; x++ {
				// Interpolate the tiny title glyphs before boosting contrast.
				i := (y/scale*width + lo + x/scale) * 4
				j := min(height-1, y/scale+1)*width*4 + (lo+x/scale)*4
				dx, dy := x%scale, y%scale
				top := (scale-dx)*gray(i) + dx*gray(i+4)
				bottom := (scale-dx)*gray(j) + dx*gray(j+4)
				v := ((scale-dy)*top+dy*bottom)/(scale*scale) - bg
				if v < 0 {
					v = -v
				}
				l := byte(max(0, min(255, 255-v*2)))
				dst := 8 + ((y+pos)*w+x+pad)*4
				buf[dst], buf[dst+1], buf[dst+2] = l, l, l
			}
		}
		pos += height*scale + pad*2
	}
	return buf
}
