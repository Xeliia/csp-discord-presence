package document

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"golang.org/x/sys/windows"
)

//go:embed ocr.ps1
var ocrScript string

// TitleReader is used only when explicitly enabled. It holds the last text
// and a digest, never a copy of the previous pixels.
type TitleReader struct {
	last    [32]byte
	text    string
	next    time.Time
	failed  [32]byte
	retryAt time.Time
	backoff time.Duration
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
	raw, width, height := readCaptionStrip(w)
	if len(raw) == 0 {
		return ""
	}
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
	current, cw, ch := readCaptionStrip(w)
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

func recognize(strip []byte) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return ""
	}
	ps := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, ps, "-NoProfile", "-NonInteractive", "-Command", ocrScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdin = bytes.NewReader(strip)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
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
	raw := make([]byte, width*height*4)
	lines, _, _ := getDIBits.Call(dst, bmp, 0, bh, uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&info)), 0)
	if lines != bh {
		return nil, 0, 0
	}
	return raw, width, height
}

// Boost contrast on dark and light themes, with padding for edge glyphs.
func enlarge(raw []byte, width, height int) []byte {
	// Repeat the same strip at three text sizes for a single OCR pass.
	const pad = 20
	gray := func(i int) int { return (int(raw[i]) + 2*int(raw[i+1]) + int(raw[i+2])) / 4 }
	bg := gray((width-1)*4 + height/2*width*4)
	lo, hi := width, 0
	for i := 0; i < width*height; i++ {
		v := gray(i*4) - bg
		if v > 50 || v < -50 {
			lo = min(lo, i%width)
			hi = max(hi, i%width+1)
		}
	}
	if lo >= hi || lo == 0 || hi == width {
		return nil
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
