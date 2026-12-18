package tray

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
	"golang.org/x/sys/windows"
)

const (
	wmClose        = 0x0010
	wmEndSession   = 0x0016
	wmContextMenu  = 0x007b
	wmCancelMode   = 0x001f
	wmIcon         = 0x8001
	ninSelect      = 0x400
	ninKeySelect   = 0x401
	nimAdd         = 0
	nimDelete      = 2
	nimSetVersion  = 4
	nifMessage     = 1
	nifIcon        = 2
	nifTip         = 4
	nifShowTip     = 0x80
	mfSeparator    = 0x800
	mfGrayed       = 1
	mfChecked      = 8
	tpmReturnCmd   = 0x100
	tpmRightButton = 2
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	registerClass   = user32.NewProc("RegisterClassExW")
	unregisterClass = user32.NewProc("UnregisterClassW")
	createWindow    = user32.NewProc("CreateWindowExW")
	destroyWindow   = user32.NewProc("DestroyWindow")
	defaultProc     = user32.NewProc("DefWindowProcW")
	registerMessage = user32.NewProc("RegisterWindowMessageW")
	getMessage      = user32.NewProc("GetMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	postMessage     = user32.NewProc("PostMessageW")
	postQuit        = user32.NewProc("PostQuitMessage")
	loadIcon        = user32.NewProc("LoadIconW")
	createMenu      = user32.NewProc("CreatePopupMenu")
	appendMenu      = user32.NewProc("AppendMenuW")
	destroyMenu     = user32.NewProc("DestroyMenu")
	trackPopup      = user32.NewProc("TrackPopupMenu")
	foreground      = user32.NewProc("SetForegroundWindow")
	getCursor       = user32.NewProc("GetCursorPos")
	notify          = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	callback        = windows.NewCallback(windowProc)
	owners          sync.Map // HWND -> *Icon. Never put Go pointers in window memory.
)

// Win32 WNDCLASSEXW, MSG and NOTIFYICONDATAW, including native pointer alignment.
type windowClass struct {
	size, style              uint32
	proc                     uintptr
	classExtra, windowExtra  int32
	instance                 windows.Handle
	icon, cursor, background uintptr
	menu, name               *uint16
	small                    uintptr
}
type point struct{ x, y int32 }
type message struct {
	window         uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	pos            point
	private        uint32
}
type iconData struct {
	size             uint32
	window           uintptr
	id, flags, event uint32
	icon             uintptr
	tip              [128]uint16
	state, mask      uint32
	info             [256]uint16
	version          uint32
	title            [64]uint16
	infoFlags        uint32
	guid             windows.GUID
	balloonIcon      uintptr
}

type Icon struct {
	controls   *app.Controls
	history    string
	exit       func()
	data       iconData
	taskbar    uintptr
	done       chan struct{}
	displaying    bool
	work          WorkSetup
	preview       PreviewSetup
	selecting        bool
	dialogOpen       bool
	previewConfirmed bool
	canvasStep       int
	canvasTopLeft point
	canvasHWND    uintptr
}

func Start(controls *app.Controls, history string, exit func(), work WorkSetup, preview PreviewSetup) (*Icon, error) {
	icon := &Icon{controls: controls, history: history, exit: exit, done: make(chan struct{}), work: work, preview: preview}
	ready := make(chan error, 1)
	go icon.loop(ready)
	if err := <-ready; err != nil {
		<-icon.done
		return nil, err
	}
	return icon, nil
}

func (i *Icon) Close() {
	select {
	case <-i.done:
		return
	default:
	}
	postMessage.Call(i.data.window, wmCancelMode, 0, 0)
	postMessage.Call(i.data.window, wmClose, 0, 0)
	<-i.done
}

func (i *Icon) shell(op uintptr) bool {
	ok, _, _ := notify.Call(op, uintptr(unsafe.Pointer(&i.data)))
	return ok != 0
}

func (i *Icon) add() bool {
	if !i.shell(nimAdd) {
		return false
	}
	if !i.shell(nimSetVersion) {
		i.shell(nimDelete)
		return false
	}
	return true
}

func (i *Icon) loop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(i.done)
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		ready <- err
		return
	}
	className := windows.StringToUTF16Ptr("CSPPresenceTrayWindow")
	wc := windowClass{instance: instance, name: className, proc: callback}
	wc.size = uint32(unsafe.Sizeof(wc))
	if a, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc))); a == 0 {
		ready <- fmt.Errorf("register tray class: %w", err)
		return
	}
	defer func() { unregisterClass.Call(uintptr(unsafe.Pointer(className)), uintptr(instance)) }()
	// A hidden top-level window receives TaskbarCreated after Explorer restarts.
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(className)), 0, 0, 0, 0, 0, 0, 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("create tray window: %w", err)
		return
	}
	defer destroyWindow.Call(hwnd)
	i.taskbar, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	handle, _, _ := loadIcon.Call(uintptr(instance), 1)
	if handle == 0 || i.taskbar == 0 {
		ready <- errors.New("Windows tray resources unavailable")
		return
	}
	i.data = iconData{window: hwnd, id: 1, flags: nifMessage | nifIcon | nifTip | nifShowTip, event: wmIcon, icon: handle, version: 4}
	i.data.size = uint32(unsafe.Sizeof(i.data))
	copy(i.data.tip[:], windows.StringToUTF16("CSP Presence · Click for controls"))
	owners.Store(hwnd, i)
	defer owners.Delete(hwnd)
	if !i.add() {
		ready <- errors.New("Windows notification area unavailable")
		return
	}
	defer i.shell(nimDelete)
	ready <- nil
	var msg message
	for {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			i.exit()
			return
		}
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func windowProc(hwnd, id, w, l uintptr) uintptr {
	if owner, ok := owners.Load(hwnd); ok {
		i := owner.(*Icon)
		switch id {
		case i.taskbar:
			// The shell can broadcast this even if the old icon survived.
			i.shell(nimDelete)
			if !i.add() {
				i.exit()
			}
			return 0
		case wmClose:
			i.cancelSetup()
			postQuit.Call(0)
			return 0
		case wmEndSession:
			if w != 0 {
				i.exit()
			}
			return 0
		case wmTimer:
			if w == setupTimer && i.selecting {
				i.cancelSetup()
				i.notify("Selection expired. Choose Set up Paint Work time to try again.", windows.MB_OK)
			} else if w == canvasTimer && i.canvasStep > 0 {
				i.cancelCanvasSetup()
				i.previewAlert("Canvas Area selection expired. Choose Set up Canvas Area to try again.", windows.MB_OK)
			}
			return 0
		case wmHotkey:
			if w == setupHotkey && i.selecting {
				i.cancelSetup()
				i.finishSetup()
			} else if w == canvasHotkey && i.canvasStep > 0 {
				i.handleCanvasHotkey()
			}
			return 0
		case wmIcon:
			switch uint16(l) {
			case wmContextMenu, ninSelect, ninKeySelect:
				if !i.displaying {
					i.displaying = true
					i.popup(point{int32(int16(w)), int32(int16(w >> 16))})
					i.displaying = false
				}
			}
			return 0
		}
	}
	result, _, _ := defaultProc.Call(hwnd, id, w, l)
	return result
}

func (i *Icon) buildMenu() uintptr {
	status := i.controls.Snapshot()
	var day storage.Day
	var err error
	if status.Tracking && !status.TrackingUnavailable {
		day, err = storage.Today(i.history, time.Now(), status.Progress)
	}
	h, _, _ := createMenu.Call()
	if h == 0 {
		return 0
	}
	entries := menu(status, day, err)
	if i.work.Reader != nil && !status.Paused {
		options := []item{{label: "Set up Paint Work time…", command: calibrate}}
		if i.work.Reader.Enabled() {
			options = append(options, item{label: "Forget Work time row…", command: forgetWork})
		}
		entries = slices.Insert(entries, len(entries)-2, options...)
	}
	if i.preview.Store != nil && status.Discord && !status.Paused {
		var options []item
		if status.PreviewConfigured {
			uploadLabel := "Upload Canvas Preview"
			if status.PreviewEnabled {
				uploadLabel = "Update Canvas Preview"
			}
			options = []item{{label: uploadLabel, command: uploadPreview}}
			if status.PreviewEnabled {
				options = append(options, item{label: "Remove Canvas Preview", command: removePreview})
			}
			if i.preview.Region != nil {
				areaLabel := "Set up Canvas Area…"
				if i.preview.Region.Configured() {
					areaLabel = "Update Canvas Area…"
				}
				options = append(options, item{label: areaLabel, command: calibrateCanvas})
				if i.preview.Region.Configured() {
					options = append(options, item{label: "Forget Canvas Area…", command: forgetCanvas})
				}
			}
			options = append(options,
				item{label: "Update Supabase Preview…", command: setupPreview},
				item{label: "Forget Supabase Preview…", command: forgetPreview},
			)
		} else {
			options = []item{{label: "Set up Canvas Preview (Supabase)…", command: setupPreview}}
		}
		entries = slices.Insert(entries, len(entries)-2, options...)
	}
	if i.preview.OpenSettings != nil {
		entries = slices.Insert(entries, len(entries)-2, item{}, item{label: "Settings…", command: openSettings})
	}
	for _, entry := range entries {
		var flags uintptr
		switch {
		case entry.label == "":
			flags = mfSeparator
		case entry.command == 0:
			flags = mfGrayed
		case entry.checked:
			flags = mfChecked
		}
		ok, _, _ := appendMenu.Call(h, flags, uintptr(entry.command), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(entry.label))))
		if ok == 0 {
			destroyMenu.Call(h)
			return 0
		}
	}
	return h
}

func (i *Icon) popup(at point) {
	h := i.buildMenu()
	if h == 0 {
		return
	}
	defer destroyMenu.Call(h)
	if at.x == -1 && at.y == -1 {
		getCursor.Call(uintptr(unsafe.Pointer(&at)))
	}
	foreground.Call(i.data.window)
	selected, _, _ := trackPopup.Call(h, tpmReturnCmd|tpmRightButton, uintptr(at.x), uintptr(at.y), 0, i.data.window, 0)
	postMessage.Call(i.data.window, 0, 0, 0)
	i.dispatch(selected)
}

func (i *Icon) dispatch(selected uintptr) {
	switch selected {
	case privacy:
		i.controls.TogglePrivacy()
	case pause:
		i.cancelSetup()
		i.controls.TogglePause()
	case calibrate:
		i.beginSetup()
	case forgetWork:
		i.cancelSetup()
		i.forgetSetup()
	case setupPreview:
		i.cancelSetup()
		i.configurePreview()
	case uploadPreview:
		i.cancelSetup()
		i.uploadPreviewNow()
	case removePreview:
		i.cancelSetup()
		i.removePreviewNow()
	case forgetPreview:
		i.cancelSetup()
		i.forgetPreviewConfig()
	case calibrateCanvas:
		i.beginCanvasSetup()
	case forgetCanvas:
		i.cancelSetup()
		i.forgetCanvasConfig()
	case openSettings:
		i.cancelSetup()
		if fn := i.preview.OpenSettings; fn != nil {
			go func() {
				if err := fn(); err != nil {
					i.previewAlert("Could not open Settings window:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
				}
			}()
		}
	case quit:
		i.exit()
	}
}

// DetachOwnedConsole closes only a console allocated exclusively to this app.
// A shared PowerShell, cmd or terminal session must stay untouched.
func DetachOwnedConsole() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	var ids [2]uint32
	n, _, _ := kernel.NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&ids[0])), 2)
	if n == 1 && ids[0] == uint32(os.Getpid()) {
		kernel.NewProc("FreeConsole").Call()
	}
}
