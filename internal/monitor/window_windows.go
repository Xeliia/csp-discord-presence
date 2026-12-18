//go:build windows

package monitor

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	procIsIconic                 = user32.NewProc("IsIconic")
	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumChildWindows         = user32.NewProc("EnumChildWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
)

var (
	enumMu         sync.Mutex
	enumTargetPIDs map[uint32]string
	enumFgHWND     uintptr
	enumResults    []Window
	enumCallback   = windows.NewCallback(enumWindowProc)
)

func enumWindowProc(hwnd uintptr, parent uintptr) uintptr {
	visible, _, _ := procIsWindowVisible.Call(hwnd)
	if visible == 0 {
		return 1
	}

	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	exe, ok := enumTargetPIDs[pid]
	if !ok || (parent != 0 && ProcessRole(exe) != "paint") {
		return 1
	}

	minimized, _, _ := procIsIconic.Call(hwnd)
	enumResults = append(enumResults, Window{
		Minimized:  minimized != 0,
		HWND:       hwnd,
		PID:        pid,
		Parent:     parent,
		ClassName:  getWindowClass(hwnd),
		Title:      getWindowTitle(hwnd),
		Foreground: hwnd == enumFgHWND,
	})
	return 1
}

// Optionally inspect descendants of Paint windows for document captions.
func VisibleWindows(targetPIDs map[uint32]string, fgHWND uintptr, children bool) ([]Window, error) {
	enumMu.Lock()
	defer enumMu.Unlock()

	enumTargetPIDs = targetPIDs
	enumFgHWND = fgHWND
	enumResults = nil
	defer func() {
		enumTargetPIDs = nil
		enumResults = nil
	}()

	r1, _, err := procEnumWindows.Call(enumCallback, 0)
	if r1 == 0 {
		return nil, fmt.Errorf("EnumWindows: %w", err)
	}

	if children {
		// EnumChildWindows includes all descendants. Only visit top-level roots.
		for _, w := range enumResults {
			// File dialogs expose folder paths in toolbar captions.
			if ProcessRole(targetPIDs[w.PID]) == "paint" && w.ClassName != "#32770" {
				procEnumChildWindows.Call(w.HWND, enumCallback, w.HWND)
			}
		}
	}
	return enumResults, nil
}

func ForegroundInfo() (hwnd uintptr, pid uint32) {
	hwnd, _, _ = procGetForegroundWindow.Call()
	if hwnd == 0 {
		return 0, 0
	}
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return hwnd, pid
}

func getWindowTitle(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	var stack [256]uint16
	buf := stack[:]
	if int(length)+1 > len(buf) {
		buf = make([]uint16, length+1)
	}
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func getWindowClass(hwnd uintptr) string {
	var buf [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
