package tray

import (
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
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

	previewDir := t.TempDir()
	previewStore := preview.OpenStore(previewDir)
	regionStore := preview.OpenRegionStore(previewDir)
	icon.preview = PreviewSetup{Store: previewStore, Region: regionStore, OpenSettings: func() error { return nil }}
	menuUnconfiguredPreview := icon.buildMenu()
	if menuUnconfiguredPreview == 0 {
		t.Fatal("missing unconfigured preview menu")
	}
	defer destroyMenu.Call(menuUnconfiguredPreview)
	if flags, _, _ := getState.Call(menuUnconfiguredPreview, openSettings, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("missing openSettings menu item")
	}
	getItemCount := user32.NewProc("GetMenuItemCount")
	getItemID := user32.NewProc("GetMenuItemID")
	count, _, _ := getItemCount.Call(menuUnconfiguredPreview)
	settingsPos := -1
	for pos := 0; pos < int(count); pos++ {
		id, _, _ := getItemID.Call(menuUnconfiguredPreview, uintptr(pos))
		if id == openSettings {
			settingsPos = pos
			break
		}
	}
	if settingsPos <= 0 {
		t.Fatalf("unexpected openSettings position: %d", settingsPos)
	}
	const mfByPosition = 0x400
	if sepFlags, _, _ := getState.Call(menuUnconfiguredPreview, uintptr(settingsPos-1), mfByPosition); sepFlags&mfSeparator == 0 {
		t.Fatalf("expected separator immediately before Settings…, got flags=%#x", sepFlags)
	}
	if flags, _, _ := getState.Call(menuUnconfiguredPreview, setupPreview, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("missing setupPreview menu item")
	}
	if flags, _, _ := getState.Call(menuUnconfiguredPreview, uploadPreview, 0); int32(flags) != -1 {
		t.Fatal("uploadPreview should not appear before configuration")
	}

	if err := previewStore.Save(preview.Config{URL: "https://example.supabase.co", SecretKey: "sb_secret_test"}); err != nil {
		t.Fatal(err)
	}
	c.SetPreviewConfigured(true)
	menuConfiguredPreview := icon.buildMenu()
	if menuConfiguredPreview == 0 {
		t.Fatal("missing configured preview menu")
	}
	defer destroyMenu.Call(menuConfiguredPreview)
	if flags, _, _ := getState.Call(menuConfiguredPreview, uploadPreview, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("expected uploadPreview item", flags)
	}
	if flags, _, _ := getState.Call(menuConfiguredPreview, removePreview, 0); int32(flags) != -1 {
		t.Fatal("removePreview should not appear before an active upload", flags)
	}

	c.SetPreviewEnabled(true)
	menuActivePreview := icon.buildMenu()
	if menuActivePreview == 0 {
		t.Fatal("missing active preview menu")
	}
	defer destroyMenu.Call(menuActivePreview)
	if flags, _, _ := getState.Call(menuActivePreview, removePreview, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("expected removePreview item once active", flags)
	}
	if flags, _, _ := getState.Call(menuActivePreview, calibrateCanvas, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("expected calibrateCanvas item", flags)
	}
	if flags, _, _ := getState.Call(menuActivePreview, forgetCanvas, 0); int32(flags) != -1 {
		t.Fatal("forgetCanvas should not appear before calibration")
	}
	if flags, _, _ := getState.Call(menuActivePreview, forgetPreview, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("expected forgetPreview item", flags)
	}

	if err := regionStore.Save(preview.Region{X: 100, Y: 80, Width: 800, Height: 600, WinWidth: 1920, WinHeight: 1080}); err != nil {
		t.Fatal(err)
	}
	menuWithRegion := icon.buildMenu()
	if menuWithRegion == 0 {
		t.Fatal("missing configured preview+region menu")
	}
	defer destroyMenu.Call(menuWithRegion)
	if flags, _, _ := getState.Call(menuWithRegion, forgetCanvas, 0); int32(flags) == -1 || flags&mfGrayed != 0 {
		t.Fatal("expected forgetCanvas after region calibration", flags)
	}

	icon.dispatch(quit)
	if !exited {
		t.Fatal("exit not handled")
	}
}
