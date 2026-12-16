package main

import (
	"encoding/binary"
	"strings"
	"time"
)

// isCSPProcessName reports whether a Windows executable name belongs to
// Clip Studio / Clip Studio Paint (case-insensitive).
func isCSPProcessName(exeName string) bool {
	return strings.Contains(strings.ToLower(exeName), "clipstudio")
}

// calcIdleDuration computes elapsed idle time from two 32-bit Windows
// GetTickCount values, handling 49.7-day uint32 wraparound cleanly.
func calcIdleDuration(nowTick32, lastInputTick32 uint32) time.Duration {
	diffMs := nowTick32 - lastInputTick32
	return time.Duration(diffMs) * time.Millisecond
}

// encodeIPCFrame serializes a Discord local IPC message as:
// [4-byte little-endian opcode][4-byte little-endian length][payload].
func encodeIPCFrame(opcode uint32, payload []byte) []byte {
	frame := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(frame[0:4], opcode)
	binary.LittleEndian.PutUint32(frame[4:8], uint32(len(payload)))
	copy(frame[8:], payload)
	return frame
}
