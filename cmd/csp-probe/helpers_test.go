package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestProcessRole(t *testing.T) {
	tests := []struct {
		exe  string
		want string
	}{
		{"CLIPStudioPaint.exe", "paint"},
		{"CLIPStudio.exe", "hub"},
		{"clipstudiopaint.exe", "paint"},
		{"CLIPStudioUpdater.exe", ""},
		{"OtherCLIPStudioPaint.exe", ""},
		{"", ""},
	}

	for _, tc := range tests {
		if got := processRole(tc.exe); got != tc.want {
			t.Errorf("processRole(%q) = %q, want %q", tc.exe, got, tc.want)
		}
	}
}

func TestCalcIdleDuration(t *testing.T) {
	tests := []struct {
		name      string
		now       uint32
		lastInput uint32
		want      time.Duration
	}{
		{
			name:      "normal elapsed time",
			now:       15_000,
			lastInput: 10_250,
			want:      4750 * time.Millisecond,
		},
		{
			name:      "zero elapsed",
			now:       42,
			lastInput: 42,
			want:      0,
		},
		{
			name:      "uint32 wraparound across MaxUint32",
			now:       500,
			lastInput: math.MaxUint32 - 999,
			want:      1500 * time.Millisecond,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := calcIdleDuration(tc.now, tc.lastInput); got != tc.want {
				t.Fatalf("calcIdleDuration(%d, %d) = %v, want %v", tc.now, tc.lastInput, got, tc.want)
			}
		})
	}
}

func TestEncodeIPCFrame(t *testing.T) {
	payload := []byte(`{"v":1,"client_id":"123"}`)
	frame := encodeIPCFrame(0, payload)

	if len(frame) != 8+len(payload) {
		t.Fatalf("len(frame) = %d, want %d", len(frame), 8+len(payload))
	}

	gotOp := binary.LittleEndian.Uint32(frame[0:4])
	gotLen := binary.LittleEndian.Uint32(frame[4:8])
	if gotOp != 0 {
		t.Fatalf("opcode = %d, want 0", gotOp)
	}
	if gotLen != uint32(len(payload)) {
		t.Fatalf("length = %d, want %d", gotLen, len(payload))
	}
	if !bytes.Equal(frame[8:], payload) {
		t.Fatalf("payload = %q, want %q", frame[8:], payload)
	}
}
