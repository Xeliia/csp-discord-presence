package tray

import (
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/document"
)

func TestWindowsMenu(t *testing.T) {
	if runtime.GOARCH == "amd64" && (unsafe.Sizeof(windowClass{}) != 80 || unsafe.Sizeof(message{}) != 48 || unsafe.Sizeof(iconData{}) != 976) {
		t.Fatal("Win32 structure layout mismatch")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	c := app.NewControls(true, true)
	exited := false
	icon := Icon{controls: c, history: filepath.Join(t.TempDir(), "missing.db"), exit: func() { exited = true }}
	icon.dispatch(privacy)
	icon.dispatch(pause)
	h := icon.buildMenu()
	if h == 0 {
		t.Fatal("failed to construct native menu")
	}
	defer destroyMenu.Call(h)
	getState := user32.NewProc("GetMenuState")
	for _, cmd := range []uintptr{privacy, pause, quit} {
		flags, _, _ := getState.Call(h, cmd, 0)
		if int32(flags) == -1 || flags&mfGrayed != 0 || (flags&mfChecked != 0) != (cmd == privacy) {
			t.Fatal("incorrect native menu flags", cmd, flags)
		}
	}
	icon.dispatch(0)
	if s := c.Snapshot(); !s.Paused || !s.Hidden || exited {
		t.Fatal("dismiss changed controls", s)
	}
	icon.dispatch(pause)
	icon.work.Reader = document.OpenWorkReader(filepath.Join(t.TempDir(), "row.json"))
	menuWithSetup := icon.buildMenu()
	if menuWithSetup == 0 {
		t.Fatal("missing setup menu")
	}
	defer destroyMenu.Call(menuWithSetup)
	flags, _, _ := getState.Call(menuWithSetup, calibrate, 0)
	if int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("missing setup action")
	}
	if flags, _, _ := getState.Call(menuWithSetup, forgetWork, 0); int32(flags) != -1 {
		t.Fatal("forget before calibration")
	}
	icon.dispatch(quit)
	if !exited {
		t.Fatal("exit not handled")
	}
}
