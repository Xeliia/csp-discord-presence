package tray

import (
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"golang.org/x/sys/windows"
)

type WorkSetup struct {
	Reader          *document.WorkReader
	TitleOCR, Share bool
}

const (
	wmTimer     = 0x0113
	wmHotkey    = 0x0312
	setupTimer  = 1
	setupHotkey = 2
)

var (
	setTimer         = user32.NewProc("SetTimer")
	killTimer        = user32.NewProc("KillTimer")
	registerHotkey   = user32.NewProc("RegisterHotKey")
	unregisterHotkey = user32.NewProc("UnregisterHotKey")
)

func (i *Icon) notify(message string, style uint32) bool {
	result, _ := windows.MessageBox(windows.HWND(i.data.window), windows.StringToUTF16Ptr(message), windows.StringToUTF16Ptr("CSP Presence · Paint Work time"), style|windows.MB_SETFOREGROUND)
	return result == 1
}

func (i *Icon) beginSetup() {
	i.cancelSetup()
	if !i.work.TitleOCR {
		i.notify("Docked canvas recognition is off. Set title_ocr = true under [general] in config.toml, restart CSP Presence and try again.", windows.MB_OK)
		return
	}
	if !i.notify("Open a docked drawing and choose Window → Information in Paint.\n\nAfter clicking OK, focus Paint, point at the W in “Work time” and press Ctrl+Shift+F8 within 60 seconds. Keep the row visible.\n\nThe shortcut reads one narrow line at your pointer using local Windows OCR. No image is saved. Only use it on the Work time label.", windows.MB_OKCANCEL) {
		return
	}
	// One explicit Windows shortcut during setup only. No input hooks.
	if ok, _, _ := registerHotkey.Call(i.data.window, setupHotkey, 0x4006, 0x77); ok == 0 {
		i.notify("Ctrl+Shift+F8 is unavailable. Check for a shortcut conflict and try again.", windows.MB_OK)
		return
	}
	i.selecting = true
	if id, _, _ := setTimer.Call(i.data.window, setupTimer, 60000, 0); id == 0 {
		i.cancelSetup()
		i.notify("Could not start selection. Try again.", windows.MB_OK)
	}
}

func (i *Icon) cancelSetup() {
	if i.selecting {
		killTimer.Call(i.data.window, setupTimer)
		unregisterHotkey.Call(i.data.window, setupHotkey)
		i.selecting = false
	}
	i.cancelCanvasSetup()
}

func (i *Icon) finishSetup() {
	if i.controls.Snapshot().Paused {
		return
	}
	var at point
	if ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&at))); ok == 0 {
		return
	}
	region, work := document.LocateWorkTime(int(at.x), int(at.y))
	if !work.Known {
		i.notify("Could not confirm Work time. Keep the English Information palette docked with the full row visible. Try again with the pointer centered on the W.", windows.MB_OK)
		return
	}
	sharing := "Sharing is off. To share this time, enable Discord and show_project_time in config.toml, then restart."
	if i.work.Share {
		sharing = "Your Discord activity will share confirmed Work time while drawing."
	}
	if !i.notify("Paint shows "+work.String()+". Does that match?\n\nOK saves the row location and label checks on this PC and enables local reading for docked drawings. "+sharing+"\n\nUse Cancel if the time is wrong.", windows.MB_OKCANCEL|windows.MB_DEFBUTTON2) {
		return
	}
	if err := i.work.Reader.Save(region); err != nil {
		i.notify("Could not save the location. Check access to the CSPPresence folder in Local AppData.", windows.MB_OK)
	}
}

func (i *Icon) forgetSetup() {
	message := "Stop reading the Work time row and remove its location from this PC?"
	if i.work.Share {
		message += "\n\nDiscord will return to showing locally recorded time as Tracked when available."
	}
	if i.notify(message, windows.MB_OKCANCEL|windows.MB_DEFBUTTON2) {
		if err := i.work.Reader.Forget(); err != nil {
			i.notify("Could not remove the saved location.", windows.MB_OK)
		}
	}
}
