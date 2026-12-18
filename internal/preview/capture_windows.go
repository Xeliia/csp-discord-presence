//go:build windows

package preview

import (
	"errors"
	"fmt"
	"runtime"
	"runtime/debug"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"golang.org/x/sys/windows"
)

const (
	paintMainClass   = "742DEA58-ED6B-4402-BC11-20DFC6D08040"
	paintCanvasClass = paintMainClass + "-E583090D-0E1A-43a2-977A-5266782BDE30"
	gaRoot           = 2
	srccopy          = 0x00CC0020
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	gdi32          = windows.NewLazySystemDLL("gdi32.dll")
	procWindowRect = user32.NewProc("GetWindowRect")
	procClientRect = user32.NewProc("GetClientRect")
	procClientScr  = user32.NewProc("ClientToScreen")
	procWindowAt   = user32.NewProc("WindowFromPoint")
	procGetAncest  = user32.NewProc("GetAncestor")
	procForeground = user32.NewProc("GetForegroundWindow")
	procSetFgWin   = user32.NewProc("SetForegroundWindow")
	procWinTextW   = user32.NewProc("GetWindowTextW")
	procWinTextLen = user32.NewProc("GetWindowTextLengthW")
	procClassNameW = user32.NewProc("GetClassNameW")
	procGetWinDC   = user32.NewProc("GetWindowDC")
	procReleaseDC  = user32.NewProc("ReleaseDC")
	procCreateDC   = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC   = gdi32.NewProc("DeleteDC")
	procCreateBmp  = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObj  = gdi32.NewProc("SelectObject")
	procDeleteObj  = gdi32.NewProc("DeleteObject")
	procBitBlt     = gdi32.NewProc("BitBlt")
	procGetDIBits  = gdi32.NewProc("GetDIBits")
)

type winPoint struct{ x, y int32 }

// FindPaintCaptureTarget locates a visible floating canvas or calibrated
// docked Paint window ready for manual preview capture.
func FindPaintCaptureTarget(exeNames []string, region *RegionStore) (hwnd uintptr, source string, err error) {
	snap, err := monitor.PaintWindows(exeNames)
	if err != nil {
		return 0, "", err
	}
	if !snap.Running {
		return 0, "", errors.New("Clip Studio Paint is not running")
	}

	var mainWin *monitor.Window
	var floatingMin bool
	for i := range snap.Windows {
		w := &snap.Windows[i]
		if w.Parent != 0 {
			continue
		}
		if w.ClassName == paintCanvasClass && w.Title != "" {
			if !w.Minimized {
				return w.HWND, "caption", nil
			}
			floatingMin = true
		}
		if w.ClassName == paintMainClass && w.Title == "CLIP STUDIO PAINT" && mainWin == nil {
			mainWin = w
		}
	}

	if mainWin != nil {
		if mainWin.Minimized {
			return 0, "", errors.New("restore Clip Studio Paint before uploading a preview")
		}
		if !region.Configured() {
			return 0, "", ErrRegionNotConfigured
		}
		return mainWin.HWND, "docked", nil
	}
	if floatingMin {
		return 0, "", errors.New("restore your floating canvas window before uploading a preview")
	}
	return 0, "", errors.New("could not find an open Clip Studio Paint window")
}

// BringToFront focuses hwnd briefly so GDI capture sees an unobstructed canvas.
func BringToFront(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procSetFgWin.Call(hwnd)
	time.Sleep(220 * time.Millisecond)
}
// ForegroundPaintWindow reports the foreground window handle when Paint's main
// docked window is currently active.
func ForegroundPaintWindow() (uintptr, bool) {
	hwnd, _, _ := procForeground.Call()
	if hwnd == 0 {
		return 0, false
	}
	if windowClass(hwnd) != paintMainClass || windowTitle(hwnd) != "CLIP STUDIO PAINT" {
		return 0, false
	}
	return hwnd, true
}

// RegionFromScreenPoints converts two screen coordinates inside hwnd into a
// validated docked canvas Region relative to hwnd's window rect.
func RegionFromScreenPoints(hwnd uintptr, x1, y1, x2, y2 int) (Region, error) {
	if hwnd == 0 || !pointBelongsTo(hwnd, x1, y1) || !pointBelongsTo(hwnd, x2, y2) {
		return Region{}, errors.New("both points must be inside the focused Paint window")
	}
	wr, ok := getWindowRect(hwnd)
	if !ok {
		return Region{}, errors.New("could not read Paint window bounds")
	}

	left := min(x1, x2) - int(wr.Left)
	top := min(y1, y2) - int(wr.Top)
	right := max(x1, x2) - int(wr.Left)
	bottom := max(y1, y2) - int(wr.Top)
	r := Region{
		X:         left,
		Y:         top,
		Width:     right - left,
		Height:    bottom - top,
		WinWidth:  int(wr.Right - wr.Left),
		WinHeight: int(wr.Bottom - wr.Top),
	}
	if !r.Valid() {
		return Region{}, errors.New("selected Canvas Area is too small (must be at least 64x64 inside Paint)")
	}
	return r, nil
}

// CapturePaintWindowSnapshot captures Paint's main docked window in memory as a
// JPEG preview image and returns its encoded bytes alongside Paint's exact window
// dimensions so visual crop coordinates map 1:1 back to Paint.
func CapturePaintWindowSnapshot(exeNames []string) (jpegBytes []byte, winW, winH int, err error) {
	snap, err := monitor.PaintWindows(exeNames)
	if err != nil {
		return nil, 0, 0, err
	}
	if !snap.Running {
		return nil, 0, 0, errors.New("Clip Studio Paint is not running. Open Paint first, then click Capture Paint Window.")
	}

	var mainWin *monitor.Window
	for i := range snap.Windows {
		w := &snap.Windows[i]
		if w.Parent == 0 && w.ClassName == paintMainClass && w.Title == "CLIP STUDIO PAINT" {
			mainWin = w
			break
		}
	}
	if mainWin == nil {
		return nil, 0, 0, errors.New("Could not find Clip Studio Paint's main window.")
	}
	if mainWin.Minimized {
		return nil, 0, 0, errors.New("Restore Clip Studio Paint from the taskbar before capturing.")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	prevFg, _, _ := procForeground.Call()
	if prevFg != 0 && prevFg != mainWin.HWND {
		defer procSetFgWin.Call(prevFg)
	}
	BringToFront(mainWin.HWND)

	wr, ok := getWindowRect(mainWin.HWND)
	if !ok {
		return nil, 0, 0, errors.New("could not read Paint window bounds")
	}
	winW, winH = int(wr.Right-wr.Left), int(wr.Bottom-wr.Top)
	if winW < 320 || winH < 200 {
		return nil, 0, 0, errors.New("Paint window is too small to capture")
	}

	defer debug.FreeOSMemory()
	bgra, err := readWindowRegionBGRA(mainWin.HWND, wr, 0, 0, winW, winH)
	if err != nil {
		return nil, 0, 0, err
	}
	jpegBytes, err = EncodeSnapshotJPEG(bgra, winW, winH, 1280)
	if err != nil {
		return nil, 0, 0, err
	}
	return jpegBytes, winW, winH, nil
}

// CaptureActiveCanvas locates an active floating or calibrated docked Paint
// canvas, brings it briefly to front, captures its PNG bytes, and restores the
// prior foreground window.
func CaptureActiveCanvas(exeNames []string, region *RegionStore) ([]byte, error) {
	hwnd, source, err := FindPaintCaptureTarget(exeNames, region)
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	prevFg, _, _ := procForeground.Call()
	if prevFg != 0 && prevFg != hwnd {
		defer procSetFgWin.Call(prevFg)
	}
	BringToFront(hwnd)
	return CaptureCanvas(hwnd, source, region)
}

// CaptureCanvas captures the floating client area or calibrated docked canvas
// from hwnd's window DC, downscales it in memory, and returns PNG bytes.
func CaptureCanvas(hwnd uintptr, source string, store *RegionStore) ([]byte, error) {
	if hwnd == 0 {
		return nil, errors.New("missing Paint window handle")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	wr, ok := getWindowRect(hwnd)
	if !ok {
		return nil, errors.New("could not read Paint window bounds")
	}
	winW, winH := int(wr.Right-wr.Left), int(wr.Bottom-wr.Top)

	var relX, relY, width, height int
	if source == "caption" || source == "window" {
		var cr windows.Rect
		if ok, _, _ := procClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr))); ok == 0 {
			return nil, errors.New("could not read floating canvas bounds")
		}
		pt := winPoint{x: cr.Left, y: cr.Top}
		if ok, _, _ := procClientScr.Call(hwnd, uintptr(unsafe.Pointer(&pt))); ok == 0 {
			return nil, errors.New("could not map floating canvas origin")
		}
		relX = int(pt.x) - int(wr.Left)
		relY = int(pt.y) - int(wr.Top)
		width = int(cr.Right - cr.Left)
		height = int(cr.Bottom - cr.Top)
		if width > 100 && height > 100 {
			relX += 2
			relY += 2
			width -= 4
			height -= 4
		}
	} else {
		reg, configured := store.Current()
		if !configured {
			return nil, ErrRegionNotConfigured
		}
		if absInt(winW-reg.WinWidth) > 4 || absInt(winH-reg.WinHeight) > 4 {
			return nil, fmt.Errorf("%w (%dx%d vs calibrated %dx%d)", ErrWindowMismatch, winW, winH, reg.WinWidth, reg.WinHeight)
		}
		relX, relY, width, height = reg.X, reg.Y, reg.Width, reg.Height
	}

	if width < 64 || height < 64 || relX < 0 || relY < 0 || relX+width > winW || relY+height > winH {
		return nil, errors.New("canvas bounds fall outside Paint window")
	}

	scrX, scrY := int(wr.Left)+relX, int(wr.Top)+relY
	if !regionVisible(hwnd, scrX, scrY, width, height) {
		return nil, ErrWindowOccluded
	}

	defer debug.FreeOSMemory()
	bgra, err := readWindowRegionBGRA(hwnd, wr, relX, relY, width, height)
	if err != nil {
		return nil, err
	}
	return EncodeThumbnailPNG(bgra, width, height)
}

func readWindowRegionBGRA(hwnd uintptr, expected windows.Rect, relX, relY, width, height int) ([]byte, error) {
	src, _, _ := procGetWinDC.Call(hwnd)
	if src == 0 {
		return nil, errors.New("GetWindowDC failed")
	}
	defer procReleaseDC.Call(hwnd, src)

	dst, _, _ := procCreateDC.Call(src)
	if dst == 0 {
		return nil, errors.New("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(dst)

	bw, bh := uintptr(width), uintptr(height)
	bmp, _, _ := procCreateBmp.Call(src, bw, bh)
	if bmp == 0 {
		return nil, errors.New("CreateCompatibleBitmap failed")
	}
	defer procDeleteObj.Call(bmp)

	old, _, _ := procSelectObj.Call(dst, bmp)
	if old == 0 {
		return nil, errors.New("SelectObject failed")
	}
	copied, _, _ := procBitBlt.Call(dst, 0, 0, bw, bh, src, uintptr(relX), uintptr(relY), srccopy)
	procSelectObj.Call(dst, old)
	if copied == 0 {
		return nil, errors.New("BitBlt failed")
	}

	if cur, ok := getWindowRect(hwnd); !ok || cur != expected {
		return nil, errors.New("Paint window moved or resized during capture")
	}

	info := [10]uint32{40, uint32(width), uint32(-height), 32<<16 | 1}
	raw := make([]byte, width*height*4)
	lines, _, _ := procGetDIBits.Call(dst, bmp, 0, bh, uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&info)), 0)
	if lines != bh {
		return nil, errors.New("GetDIBits failed")
	}
	return raw, nil
}

func regionVisible(hwnd uintptr, x, y, w, h int) bool {
	inset := min(8, min(w, h)/4)
	points := [5][2]int{
		{x + inset, y + inset},
		{x + w - 1 - inset, y + inset},
		{x + inset, y + h - 1 - inset},
		{x + w - 1 - inset, y + h - 1 - inset},
		{x + w/2, y + h/2},
	}
	for _, pt := range points {
		if !pointBelongsTo(hwnd, pt[0], pt[1]) {
			return false
		}
	}
	return true
}

func pointBelongsTo(hwnd uintptr, x, y int) bool {
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return false
	}
	packed := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	hitWnd, _, _ := procWindowAt.Call(packed)
	if hitWnd == 0 {
		return false
	}
	if hitWnd == hwnd {
		return true
	}
	root, _, _ := procGetAncest.Call(hitWnd, gaRoot)
	return root == hwnd
}

func getWindowRect(hwnd uintptr) (windows.Rect, bool) {
	var r windows.Rect
	ok, _, _ := procWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func windowTitle(hwnd uintptr) string {
	length, _, _ := procWinTextLen.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	n, _, _ := procWinTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func windowClass(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
