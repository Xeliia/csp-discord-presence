//go:build windows

package main

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procEnumChildWindows         = user32.NewProc("EnumChildWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextLengthW     = user32.NewProc("GetWindowTextLengthW")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetClassNameW            = user32.NewProc("GetClassNameW")
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetLastInputInfo         = user32.NewProc("GetLastInputInfo")
	procGetTickCount             = kernel32.NewProc("GetTickCount")
)

type processInfo struct {
	PID     uint32
	ExeName string
}

type windowInfo struct {
	HWND       uintptr
	PID        uint32
	Parent     uintptr
	ClassName  string
	Title      string
	Foreground bool
}

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

var (
	enumMu         sync.Mutex
	enumTargetPIDs map[uint32]string
	enumFgHWND     uintptr
	enumResults    []windowInfo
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
	if !ok || (parent != 0 && processRole(exe) != "paint") {
		return 1
	}

	enumResults = append(enumResults, windowInfo{
		HWND:       hwnd,
		PID:        pid,
		Parent:     parent,
		ClassName:  getWindowClass(hwnd),
		Title:      getWindowTitle(hwnd),
		Foreground: hwnd == enumFgHWND,
	})
	return 1
}

// listProcesses snapshots all running processes on the system.
func listProcesses() ([]processInfo, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("CreateToolhelp32Snapshot: %w", err)
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, fmt.Errorf("Process32First: %w", err)
	}

	var procs []processInfo
	for {
		procs = append(procs, processInfo{
			PID:     entry.ProcessID,
			ExeName: windows.UTF16ToString(entry.ExeFile[:]),
		})
		if err := windows.Process32Next(snap, &entry); err != nil {
			if err == windows.ERROR_NO_MORE_FILES {
				break
			}
			return nil, fmt.Errorf("Process32Next: %w", err)
		}
	}
	return procs, nil
}

// Optionally inspect descendants of Paint windows for document captions.
func listVisibleWindows(targetPIDs map[uint32]string, fgHWND uintptr, children bool) ([]windowInfo, error) {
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
			if processRole(targetPIDs[w.PID]) == "paint" && w.ClassName != "#32770" {
				procEnumChildWindows.Call(w.HWND, enumCallback, w.HWND)
			}
		}
	}
	return enumResults, nil
}

func getForegroundInfo() (hwnd uintptr, pid uint32) {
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
	buf := make([]uint16, length+1)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func getWindowClass(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// getSystemIdleDuration returns elapsed time since the last user input event.
func getSystemIdleDuration() (time.Duration, error) {
	var lii lastInputInfo
	lii.cbSize = uint32(unsafe.Sizeof(lii))

	r1, _, err := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii)))
	if r1 == 0 {
		return 0, fmt.Errorf("GetLastInputInfo: %w", err)
	}

	nowTick, _, _ := procGetTickCount.Call()
	return calcIdleDuration(uint32(nowTick), lii.dwTime), nil
}
