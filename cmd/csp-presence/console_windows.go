package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

var kernel32 = windows.NewLazySystemDLL("kernel32.dll")

func hasOutput(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := windows.GetFileType(windows.Handle(f.Fd()))
	return err == nil
}

func bindConsole() {
	// A GUI process can inherit redirected streams. Preserve those pipes.
	for _, stream := range []**os.File{&os.Stdout, &os.Stderr} {
		if !hasOutput(*stream) {
			if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
				*stream = f
			}
		}
	}
}

func attachParentConsole() {
	if hasOutput(os.Stdout) && hasOutput(os.Stderr) {
		return
	}
	const parent = 0xffffffff
	if ok, _, _ := kernel32.NewProc("AttachConsole").Call(parent); ok != 0 {
		bindConsole()
	}
}

func ensureConsole() {
	if hasOutput(os.Stdout) {
		return
	}
	if ok, _, _ := kernel32.NewProc("AllocConsole").Call(); ok != 0 {
		bindConsole()
	}
}

func reportError(err error) {
	if hasOutput(os.Stderr) {
		fmt.Fprintln(os.Stderr, "CSP Presence:", err)
		return
	}
	// Explorer launches have no standard streams. Never fail invisibly.
	windows.MessageBox(0, windows.StringToUTF16Ptr(err.Error()), windows.StringToUTF16Ptr("CSP Presence"), windows.MB_OK|windows.MB_ICONERROR)
}
