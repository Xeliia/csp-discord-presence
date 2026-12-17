//go:build windows

package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func probeDiscordPipe() (*os.File, error) {
	for i := 0; i < 10; i++ {
		path := fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
		ptr, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return nil, err
		}
		h, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE,
			0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			return os.NewFile(uintptr(h), path), nil
		}
	}
	return nil, fmt.Errorf("cannot open discord-ipc-0..9 (is Discord desktop running?)")
}

// Only an explicit app ID opts into a temporary, fixed-text activity.
func testDiscordPresence(appID string) (func(), error) {
	pipe, err := probeDiscordPipe()
	if err != nil {
		return nil, err
	}
	if appID == "" {
		defer pipe.Close()
		fmt.Printf("[Discord] opened %s (activity test skipped)\n", pipe.Name())
		return nil, nil
	}

	handshake := map[string]any{"v": 1, "client_id": appID}
	if err := exchangeIPC(pipe, ipcOpcodeHandshake, handshake, ""); err != nil {
		pipe.Close()
		return nil, fmt.Errorf("handshake on %s: %w", pipe.Name(), err)
	}
	fmt.Printf("[Discord] READY on %s\n", pipe.Name())

	setActivity := func(activity map[string]string) error {
		nonce := fmt.Sprintf("phase0-%d", time.Now().UnixNano())
		return exchangeIPC(pipe, ipcOpcodeFrame, map[string]any{
			"cmd":   "SET_ACTIVITY",
			"nonce": nonce,
			"args":  map[string]any{"pid": os.Getpid(), "activity": activity},
		}, nonce)
	}
	if err := setActivity(map[string]string{"details": "Phase 0 Probe", "state": "Testing Discord IPC"}); err != nil {
		pipe.Close()
		return nil, fmt.Errorf("SET_ACTIVITY: %w", err)
	}
	fmt.Println("[Discord] SET_ACTIVITY acknowledged")

	return func() {
		defer pipe.Close()
		if err := setActivity(nil); err != nil {
			fmt.Printf("[Discord] clear failed: %v\n", err)
			return
		}
		fmt.Println("[Discord] clear acknowledged")
	}, nil
}
