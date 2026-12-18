package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/tray"
	"golang.org/x/sys/windows"
)

// Requires the application icon here and an interactive Explorer session.
// This never starts the watcher, opens Paint, or contacts Discord.
func TestWindowsTrayLifecycle(t *testing.T) {
	if os.Getenv("CSP_TRAY_INTEGRATION") != "1" {
		t.Skip("set CSP_TRAY_INTEGRATION=1 to briefly register the notification icon")
	}
	for range 2 {
		ctx, cancel := context.WithCancel(t.Context())
		icon, err := tray.Start(app.NewControls(false, false), filepath.Join(t.TempDir(), "missing.db"), cancel, tray.WorkSetup{}, tray.PreviewSetup{})
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if !simulateTaskbarCreated() || ctx.Err() != nil {
			icon.Close()
			cancel()
			t.Fatal("tray failed to re-register on TaskbarCreated")
		}
		done := make(chan struct{})
		go func() { icon.Close(); icon.Close(); close(done) }()
		select {
		case <-done:
			if ctx.Err() == nil {
				cancel()
				t.Fatal("message loop did not signal exit")
			}
		case <-time.After(5 * time.Second):
			cancel()
			t.Fatal("tray did not shut down")
		}
		cancel()
	}
}

// Send the registered message to this test's own window only. No broadcast
// or Explorer restart is required, and no user's watcher is touched.
func simulateTaskbarCreated() bool {
	user32 := windows.NewLazySystemDLL("user32.dll")
	find := user32.NewProc("FindWindowExW")
	class := windows.StringToUTF16Ptr("CSPPresenceTrayWindow")
	event, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	var hwnd uintptr
	for event != 0 {
		hwnd, _, _ = find.Call(0, hwnd, uintptr(unsafe.Pointer(class)), 0)
		if hwnd == 0 {
			break
		}
		var pid uint32
		user32.NewProc("GetWindowThreadProcessId").Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid == uint32(os.Getpid()) {
			sent, _, _ := user32.NewProc("SendMessageTimeoutW").Call(hwnd, event, 0, 0, 2, 3000, 0)
			return sent != 0
		}
	}
	return false
}
