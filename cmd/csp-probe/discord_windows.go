//go:build windows

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

const (
	ipcOpcodeHandshake = 0
	ipcOpcodeFrame     = 1
	maxIPCFrameBytes   = 1 << 20 // 1 MiB safety cap
)

// probeDiscordPipe scans \\.\pipe\discord-ipc-0..9 for an active Discord desktop client.
func probeDiscordPipe() (string, windows.Handle, error) {
	for i := 0; i < 10; i++ {
		pipePath := fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i)
		ptr, err := windows.UTF16PtrFromString(pipePath)
		if err != nil {
			continue
		}
		h, err := windows.CreateFile(
			ptr,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0,
			nil,
			windows.OPEN_EXISTING,
			0,
			0,
		)
		if err == nil {
			return pipePath, h, nil
		}
	}
	return "", windows.InvalidHandle, fmt.Errorf("no active discord-ipc-0..9 pipe found (is Discord desktop running?)")
}

func writeIPCFrame(h windows.Handle, opcode uint32, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	frame := encodeIPCFrame(opcode, raw)
	var written uint32
	if err := windows.WriteFile(h, frame, &written, nil); err != nil {
		return fmt.Errorf("WriteFile: %w", err)
	}
	if int(written) != len(frame) {
		return fmt.Errorf("short write: %d of %d bytes", written, len(frame))
	}
	return nil
}

func readIPCFrame(h windows.Handle) (uint32, []byte, error) {
	header := make([]byte, 8)
	if err := readFullHandle(h, header); err != nil {
		return 0, nil, err
	}
	opcode := binary.LittleEndian.Uint32(header[0:4])
	length := binary.LittleEndian.Uint32(header[4:8])
	if length > maxIPCFrameBytes {
		return 0, nil, fmt.Errorf("IPC frame too large: %d bytes", length)
	}
	body := make([]byte, length)
	if err := readFullHandle(h, body); err != nil {
		return 0, nil, err
	}
	return opcode, body, nil
}

func readFullHandle(h windows.Handle, buf []byte) error {
	offset := 0
	for offset < len(buf) {
		var n uint32
		if err := windows.ReadFile(h, buf[offset:], &n, nil); err != nil {
			return fmt.Errorf("ReadFile: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("unexpected EOF on Discord IPC pipe")
		}
		offset += int(n)
	}
	return nil
}

// testDiscordPresence probes the Discord IPC pipe and optionally sends a handshake
// and SET_ACTIVITY test payload when appID is non-empty.
func testDiscordPresence(appID string) (cleanup func(), summary string, err error) {
	pipePath, h, err := probeDiscordPipe()
	if err != nil {
		return func() {}, "", err
	}

	if appID == "" {
		_ = windows.CloseHandle(h)
		return func() {}, fmt.Sprintf("pipe found at %s (handshake skipped: pass -discord-app-id to test SET_ACTIVITY)", pipePath), nil
	}

	handshake := map[string]any{
		"v":         1,
		"client_id": appID,
	}
	if err := writeIPCFrame(h, ipcOpcodeHandshake, handshake); err != nil {
		_ = windows.CloseHandle(h)
		return func() {}, "", fmt.Errorf("handshake write on %s: %w", pipePath, err)
	}
	op, hsResp, err := readIPCFrame(h)
	if err != nil {
		_ = windows.CloseHandle(h)
		return func() {}, "", fmt.Errorf("handshake read on %s: %w", pipePath, err)
	}

	activityPayload := map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": fmt.Sprintf("phase0-%d", time.Now().UnixNano()),
		"args": map[string]any{
			"pid": os.Getpid(),
			"activity": map[string]any{
				"details": "Phase 0 Probe",
				"state":   "Testing Discord IPC",
			},
		},
	}
	if err := writeIPCFrame(h, ipcOpcodeFrame, activityPayload); err != nil {
		_ = windows.CloseHandle(h)
		return func() {}, "", fmt.Errorf("SET_ACTIVITY write: %w", err)
	}
	_, actResp, err := readIPCFrame(h)
	if err != nil {
		_ = windows.CloseHandle(h)
		return func() {}, "", fmt.Errorf("SET_ACTIVITY read: %w", err)
	}

	cleanup = func() {
		clearPayload := map[string]any{
			"cmd":   "SET_ACTIVITY",
			"nonce": fmt.Sprintf("phase0-clear-%d", time.Now().UnixNano()),
			"args": map[string]any{
				"pid":      os.Getpid(),
				"activity": nil,
			},
		}
		_ = writeIPCFrame(h, ipcOpcodeFrame, clearPayload)
		_ = windows.CloseHandle(h)
	}

	summary = fmt.Sprintf("connected on %s | handshake op=%d resp=%s | SET_ACTIVITY resp=%s",
		pipePath, op, string(hsResp), string(actResp))
	return cleanup, summary, nil
}
