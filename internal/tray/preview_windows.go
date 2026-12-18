//go:build windows

package tray

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/Xeliia/csp-discord-presence/internal/preview"
	"golang.org/x/sys/windows"
)

type PreviewSetup struct {
	Store        *preview.Store
	Region       *preview.RegionStore
	Manager      *preview.Manager
	ProcessNames []string
	OpenSettings func() error
}

const (
	canvasTimer   = 3
	canvasHotkey  = 4
	nimModify     = 1
	nifInfo       = 0x10
	niifInfo      = 0x1
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsBorder      = 0x00800000
	wsTabStop     = 0x00010000
	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsExDlgModal  = 0x00000001
	esAutoHScroll = 0x0080
	esPassword    = 0x0020
	bsPushButton  = 0x00000000
	bsDefPushBtn  = 0x00000001
	wmDestroy     = 0x0002
	wmSetFont     = 0x0030
	wmCommand     = 0x0111
	idOK          = 1
	idCancel      = 2
	idURLEdit     = 101
	idKeyEdit     = 102
	idBucketEdit  = 103
	spiWorkArea   = 0x0030
	colorBtnFace  = 15
	defaultGUIFnt = 17
)

var (
	gdi32             = windows.NewLazySystemDLL("gdi32.dll")
	procGetStockObj   = gdi32.NewProc("GetStockObject")
	procSendMessageW  = user32.NewProc("SendMessageW")
	procTranslateMsg  = user32.NewProc("TranslateMessage")
	procIsDialogMsgW  = user32.NewProc("IsDialogMessageW")
	procEnableWindow  = user32.NewProc("EnableWindow")
	procSetFocus      = user32.NewProc("SetFocus")
	procGetWindowTxtW = user32.NewProc("GetWindowTextW")
	procGetWinTxtLenW = user32.NewProc("GetWindowTextLengthW")
	procSysParamInfoW = user32.NewProc("SystemParametersInfoW")

	dialogClassOnce sync.Once
	dialogClassErr  error
	dialogCallback  = windows.NewCallback(supabaseDialogProc)
	activeDialogs   sync.Map // HWND -> *supabaseDialog
)

type rect struct{ left, top, right, bottom int32 }

type supabaseDialog struct {
	hwnd       uintptr
	urlEdit    uintptr
	keyEdit    uintptr
	bucketEdit uintptr
	cfg        preview.Config
	accepted   bool
	done       bool
}

func (i *Icon) previewAlert(message string, style uint32) bool {
	result, _ := windows.MessageBox(
		windows.HWND(i.data.window),
		windows.StringToUTF16Ptr(message),
		windows.StringToUTF16Ptr("CSP Presence · Canvas Preview"),
		style|windows.MB_SETFOREGROUND,
	)
	return result == 1
}

func (i *Icon) configurePreview() {
	if i.preview.Store == nil || i.dialogOpen {
		return
	}
	i.dialogOpen = true
	defer func() { i.dialogOpen = false }()

	var draft *preview.Config
	if i.preview.Store.Configured() {
		if existing, err := i.preview.Store.Load(); err == nil {
			// Prefill URL and bucket only; keep existing key in memory until submit.
			copyCfg := existing
			draft = &copyCfg
		}
	}

	for {
		entered, ok := promptSupabaseConfig(i.data.window, draft)
		if !ok {
			return
		}
		if entered.SecretKey == "" && draft != nil && draft.SecretKey != "" {
			entered.SecretKey = draft.SecretKey
		}

		draft = &entered
		if err := entered.Validate(); err != nil {
			i.previewAlert(err.Error(), windows.MB_OK|windows.MB_ICONERROR)
			continue
		}

		client, err := preview.NewClient(entered)
		if err != nil {
			i.previewAlert(err.Error(), windows.MB_OK|windows.MB_ICONERROR)
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		info, err := client.CheckBucket(ctx)
		cancel()
		if err != nil {
			i.previewAlert(
				"Could not connect to Supabase Storage:\n\n"+err.Error()+"\n\nCheck your Project URL, Secret key, and bucket name.",
				windows.MB_OK|windows.MB_ICONERROR,
			)
			continue
		}
		if !info.Public {
			i.previewAlert(
				fmt.Sprintf("Bucket %q has public = false.\n\nRun scripts/supabase-preview.sql (or set public = true with zero storage.objects policies) so Discord can load short preview URLs.", info.ID),
				windows.MB_OK|windows.MB_ICONERROR,
			)
			continue
		}

		if err := i.preview.Store.Save(entered); err != nil {
			i.previewAlert("Could not save Supabase credentials:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
			return
		}
		i.controls.SetPreviewConfigured(true)
		i.previewAlert(
			"Supabase Canvas Preview saved privately in your local Windows profile (%LOCALAPPDATA%\\CSPPresence).\n\nUse \"Upload Canvas Preview\" in the tray menu whenever you want to share a snapshot.",
			windows.MB_OK,
		)
		return
	}
}

func (i *Icon) uploadPreviewNow() {
	if i.preview.Store == nil || i.preview.Manager == nil || i.dialogOpen {
		return
	}
	status := i.controls.Snapshot()
	if !status.Discord || !status.PreviewConfigured || status.Paused {
		return
	}
	if !i.previewConfirmed {
		i.dialogOpen = true
		const notice = "Upload a snapshot of your current canvas to Discord?\n\n• A single compressed PNG of your canvas is uploaded to your Supabase Storage bucket and shown on Discord.\n• Anyone who sees your Discord status (and Discord's media proxy cache) can fetch it while active.\n• It stays until you click Update/Remove Canvas Preview, hide activity, pause, close Paint, or quit."
		ok := i.previewAlert(notice, windows.MB_OKCANCEL|windows.MB_DEFBUTTON2)
		i.dialogOpen = false
		if !ok {
			return
		}
		i.previewConfirmed = true
	}

	hwnd, source, err := preview.FindPaintCaptureTarget(i.preview.ProcessNames, i.preview.Region)
	if err != nil {
		i.previewAlert(err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}

	preview.BringToFront(hwnd)
	pngBytes, err := preview.CaptureCanvas(hwnd, source, i.preview.Region)
	if err != nil {
		i.previewAlert("Could not capture canvas:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	n, err := i.preview.Manager.Upload(ctx, pngBytes)
	cancel()
	if err != nil {
		i.previewAlert("Could not upload canvas preview:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}

	i.controls.SetPreviewEnabled(true)
	i.showBalloon(
		"CSP Presence",
		fmt.Sprintf("Canvas preview uploaded (%.1f KiB). Discord updates within ~15s.", float64(n)/1024.0),
	)
}

func (i *Icon) removePreviewNow() {
	if i.preview.Manager == nil || i.dialogOpen {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err := i.preview.Manager.Clear(ctx)
	cancel()
	if err != nil {
		i.previewAlert("Could not remove canvas preview from Supabase:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}
	i.controls.SetPreviewEnabled(false)
	i.previewAlert("Canvas preview removed from Supabase. Discord will revert to the CSP logo.", windows.MB_OK)
}

func (i *Icon) beginCanvasSetup() {
	i.cancelSetup()
	if i.preview.Region == nil || i.dialogOpen {
		return
	}
	i.dialogOpen = true
	ok := i.previewAlert(
		"Open a docked drawing in Clip Studio Paint.\n\nAfter clicking OK:\n1. Focus Paint, point inside the TOP-LEFT corner of your canvas, and press Ctrl+Shift+F9.\n2. Point inside the BOTTOM-RIGHT corner of your canvas and press Ctrl+Shift+F9.\n\nOnly the area inside those two points will be captured. Re-run this if you resize Paint or change panel layout.",
		windows.MB_OKCANCEL,
	)
	i.dialogOpen = false
	if !ok {
		return
	}
	if reg, _, _ := registerHotkey.Call(i.data.window, canvasHotkey, 0x4006, 0x78); reg == 0 {
		i.previewAlert("Ctrl+Shift+F9 is unavailable. Check for a shortcut conflict and try again.", windows.MB_OK)
		return
	}
	i.canvasStep = 1
	i.canvasHWND = 0
	i.setTip("CSP Presence · Point at canvas TOP-LEFT and press Ctrl+Shift+F9")
	if id, _, _ := setTimer.Call(i.data.window, canvasTimer, 60000, 0); id == 0 {
		i.cancelCanvasSetup()
		i.previewAlert("Could not start Canvas Area selection. Try again.", windows.MB_OK)
	}
}

func (i *Icon) cancelCanvasSetup() {
	if i.canvasStep > 0 {
		killTimer.Call(i.data.window, canvasTimer)
		unregisterHotkey.Call(i.data.window, canvasHotkey)
		i.canvasStep = 0
		i.canvasHWND = 0
		i.setTip("CSP Presence · Click for controls")
	}
}

func (i *Icon) handleCanvasHotkey() {
	if i.canvasStep == 0 || i.preview.Region == nil {
		return
	}
	var at point
	if ok, _, _ := getCursor.Call(uintptr(unsafe.Pointer(&at))); ok == 0 {
		i.cancelCanvasSetup()
		return
	}
	hwnd, ok := preview.ForegroundPaintWindow()
	if !ok {
		i.cancelCanvasSetup()
		i.previewAlert("Focus Clip Studio Paint's main window first, then choose Set up Canvas Area again.", windows.MB_OK)
		return
	}
	if i.canvasStep == 1 {
		i.canvasHWND = hwnd
		i.canvasTopLeft = at
		i.canvasStep = 2
		i.setTip("CSP Presence · Point at canvas BOTTOM-RIGHT and press Ctrl+Shift+F9")
		setTimer.Call(i.data.window, canvasTimer, 60000, 0)
		return
	}

	topLeft, expectedHWND := i.canvasTopLeft, i.canvasHWND
	i.cancelCanvasSetup()
	if hwnd != expectedHWND {
		i.previewAlert("Paint window changed during selection. Choose Set up Canvas Area again.", windows.MB_OK)
		return
	}
	reg, err := preview.RegionFromScreenPoints(hwnd, int(topLeft.x), int(topLeft.y), int(at.x), int(at.y))
	if err != nil {
		i.previewAlert(err.Error(), windows.MB_OK|windows.MB_ICONERROR)
		return
	}
	i.dialogOpen = true
	confirmed := i.previewAlert(
		fmt.Sprintf("Save docked Canvas Area (%d × %d px inside %d × %d Paint window)?\n\nPaint toolbars and panels outside this rectangle will not be captured.", reg.Width, reg.Height, reg.WinWidth, reg.WinHeight),
		windows.MB_OKCANCEL,
	)
	i.dialogOpen = false
	if !confirmed {
		return
	}
	if err := i.preview.Region.Save(reg); err != nil {
		i.previewAlert("Could not save Canvas Area:\n\n"+err.Error(), windows.MB_OK|windows.MB_ICONERROR)
	}
}

func (i *Icon) forgetCanvasConfig() {
	if i.preview.Region == nil || i.dialogOpen {
		return
	}
	i.dialogOpen = true
	defer func() { i.dialogOpen = false }()

	if !i.previewAlert("Forget your saved docked Canvas Area bounds?", windows.MB_OKCANCEL|windows.MB_DEFBUTTON2) {
		return
	}
	if err := i.preview.Region.Forget(); err != nil {
		i.previewAlert("Could not remove saved Canvas Area.", windows.MB_OK|windows.MB_ICONERROR)
	}
}

func (i *Icon) setTip(text string) {
	if i.data.window == 0 {
		return
	}
	clear(i.data.tip[:])
	copy(i.data.tip[:], windows.StringToUTF16(text))
	i.shell(nimModify)
}

func (i *Icon) showBalloon(title, message string) {
	if i.data.window == 0 {
		return
	}
	origFlags := i.data.flags
	i.data.flags = nifMessage | nifIcon | nifTip | nifShowTip | nifInfo
	i.data.infoFlags = niifInfo
	clear(i.data.title[:])
	clear(i.data.info[:])
	copy(i.data.title[:], windows.StringToUTF16(title))
	copy(i.data.info[:], windows.StringToUTF16(message))
	i.shell(nimModify)
	i.data.flags = origFlags
	i.data.infoFlags = 0
	clear(i.data.title[:])
	clear(i.data.info[:])
}

func (i *Icon) forgetPreviewConfig() {
	if i.preview.Store == nil || i.dialogOpen {
		return
	}
	i.dialogOpen = true
	defer func() { i.dialogOpen = false }()

	if !i.previewAlert("Forget your saved Supabase Canvas Preview credentials from this PC?", windows.MB_OKCANCEL|windows.MB_DEFBUTTON2) {
		return
	}
	if i.preview.Manager != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = i.preview.Manager.Clear(ctx)
		cancel()
	}
	if err := i.preview.Store.Forget(); err != nil {
		i.previewAlert("Could not remove saved Supabase credentials.", windows.MB_OK|windows.MB_ICONERROR)
		return
	}
	i.controls.SetPreviewConfigured(false)
}

func ensureDialogClass(instance windows.Handle) error {
	dialogClassOnce.Do(func() {
		wc := windowClass{
			instance:   instance,
			name:       windows.StringToUTF16Ptr("CSPPresenceSupabaseDialog"),
			proc:       dialogCallback,
			background: uintptr(colorBtnFace + 1),
		}
		wc.size = uint32(unsafe.Sizeof(wc))
		atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			dialogClassErr = fmt.Errorf("register dialog class: %w", err)
		}
	})
	return dialogClassErr
}

func promptSupabaseConfig(owner uintptr, existing *preview.Config) (preview.Config, bool) {
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		return preview.Config{}, false
	}
	if err := ensureDialogClass(instance); err != nil {
		return preview.Config{}, false
	}

	const winW, winH = 468, 320
	posX, posY := 120, 120
	var wa rect
	if ok, _, _ := procSysParamInfoW.Call(spiWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0); ok != 0 {
		posX = int(wa.left) + (int(wa.right-wa.left)-winW)/2
		posY = int(wa.top) + (int(wa.bottom-wa.top)-winH)/2
	}

	dlg := &supabaseDialog{}
	hwnd, _, _ := createWindow.Call(
		wsExDlgModal,
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("CSPPresenceSupabaseDialog"))),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("CSP Presence · Supabase Canvas Preview"))),
		wsOverlapped|wsCaption|wsSysMenu|wsVisible,
		uintptr(posX), uintptr(posY), winW, winH,
		owner, 0, uintptr(instance), 0,
	)
	if hwnd == 0 {
		return preview.Config{}, false
	}
	dlg.hwnd = hwnd
	activeDialogs.Store(hwnd, dlg)
	defer activeDialogs.Delete(hwnd)

	guiFont, _, _ := procGetStockObj.Call(defaultGUIFnt)

	addControl := func(className, text string, exStyle, style uintptr, x, y, w, h, id int) uintptr {
		ctrl, _, _ := createWindow.Call(
			exStyle,
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(className))),
			uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))),
			style,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, uintptr(id), uintptr(instance), 0,
		)
		if ctrl != 0 && guiFont != 0 {
			procSendMessageW.Call(ctrl, wmSetFont, guiFont, 1)
		}
		return ctrl
	}

	prefillURL := ""
	prefillBucket := preview.DefaultBucket
	keyLabel := "Secret Key (sb_secret_...):"
	if existing != nil {
		prefillURL = existing.URL
		if strings.TrimSpace(existing.Bucket) != "" {
			prefillBucket = existing.Bucket
		}
		if existing.SecretKey != "" {
			keyLabel = "Secret Key (leave blank to keep saved key):"
		}
	}

	addControl("STATIC", "Use a dedicated empty Supabase project (csp-previews bucket, public = true). Credentials are stored privately on this PC only.", 0, wsChild|wsVisible, 16, 14, 420, 40, 0)
	addControl("STATIC", "Project URL (https://your-ref.supabase.co):", 0, wsChild|wsVisible, 16, 62, 420, 18, 0)
	dlg.urlEdit = addControl("EDIT", prefillURL, 0, wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll, 16, 82, 420, 24, idURLEdit)

	addControl("STATIC", keyLabel, 0, wsChild|wsVisible, 16, 116, 420, 18, 0)
	dlg.keyEdit = addControl("EDIT", "", 0, wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll|esPassword, 16, 136, 420, 24, idKeyEdit)

	addControl("STATIC", "Storage Bucket:", 0, wsChild|wsVisible, 16, 170, 420, 18, 0)
	dlg.bucketEdit = addControl("EDIT", prefillBucket, 0, wsChild|wsVisible|wsBorder|wsTabStop|esAutoHScroll, 16, 190, 420, 24, idBucketEdit)

	addControl("BUTTON", "Save && Test", 0, wsChild|wsVisible|wsTabStop|bsDefPushBtn, 232, 234, 102, 28, idOK)
	addControl("BUTTON", "Cancel", 0, wsChild|wsVisible|wsTabStop|bsPushButton, 344, 234, 92, 28, idCancel)

	if owner != 0 {
		procEnableWindow.Call(owner, 0)
		defer procEnableWindow.Call(owner, 1)
	}
	foreground.Call(hwnd)
	if prefillURL == "" && dlg.urlEdit != 0 {
		procSetFocus.Call(dlg.urlEdit)
	} else if dlg.keyEdit != 0 {
		procSetFocus.Call(dlg.keyEdit)
	}

	var msg message
	for !dlg.done {
		n, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) <= 0 {
			destroyWindow.Call(hwnd)
			break
		}
		handled, _, _ := procIsDialogMsgW.Call(hwnd, uintptr(unsafe.Pointer(&msg)))
		if handled == 0 {
			procTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
	return dlg.cfg, dlg.accepted
}

func supabaseDialogProc(hwnd, id, w, l uintptr) uintptr {
	if raw, ok := activeDialogs.Load(hwnd); ok {
		d := raw.(*supabaseDialog)
		switch id {
		case wmCommand:
			cmd := uint16(w)
			switch cmd {
			case idOK:
				d.cfg = preview.Config{
					URL:       readControlText(d.urlEdit),
					SecretKey: readControlText(d.keyEdit),
					Bucket:    readControlText(d.bucketEdit),
				}
				d.accepted = true
				destroyWindow.Call(hwnd)
				return 0
			case idCancel:
				d.accepted = false
				destroyWindow.Call(hwnd)
				return 0
			}
		case wmClose:
			d.accepted = false
			destroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			d.done = true
			return 0
		}
	}
	res, _, _ := defaultProc.Call(hwnd, id, w, l)
	return res
}

func readControlText(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	length, _, _ := procGetWinTxtLenW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	n, _, _ := procGetWindowTxtW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(windows.UTF16ToString(buf[:n]))
}
