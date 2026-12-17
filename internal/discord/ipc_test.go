package discord

import (
	"bytes"
	"encoding/binary"

	"strings"
	"testing"
)

func TestCheckReply(t *testing.T) {
	for _, tc := range []struct {
		name, body, nonce string
		ok                bool
	}{
		{"ready", `{"cmd":"DISPATCH","evt":"READY","data":{"user":{"username":"private"}}}`, "", true},
		{"rejected handshake", `{"cmd":"DISPATCH","evt":"ERROR","data":{"code":4000,"message":"private"}}`, "", false},
		{"activity", `{"cmd":"SET_ACTIVITY","nonce":"set","data":{"state":"private"},"evt":null}`, "set", true},
		{"clear", `{"cmd":"SET_ACTIVITY","nonce":"clear","data":null}`, "clear", true},
		{"wrong nonce", `{"cmd":"SET_ACTIVITY","nonce":"set"}`, "clear", false},
		{"wrong command", `{"cmd":"OTHER","nonce":"set"}`, "set", false},
		{"rejected activity", `{"cmd":"SET_ACTIVITY","nonce":"set","evt":"ERROR","data":{"code":4001,"message":"private"}}`, "set", false},
		{"unexpected dispatch", `{"cmd":"DISPATCH","evt":"READY"}`, "set", false},
		{"malformed", `{"private"`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := decodeReply([]byte(tc.body), tc.nonce)
			if (err == nil) != tc.ok {
				t.Fatalf("checkReply returned %v, want success=%v", err, tc.ok)
			}
			if err != nil && strings.Contains(err.Error(), "private") {
				t.Fatalf("leaked reply contents: %v", err)
			}
		})
	}
}

func TestReadIPCFrameRejectsInvalidLengths(t *testing.T) {
	oversized := make([]byte, 8)
	binary.LittleEndian.PutUint32(oversized[4:], maxIPCFrameBytes+1)
	for _, data := range [][]byte{oversized, {1, 0}, encodeIPCFrame(1, []byte("abc"))[:10]} {
		if _, _, err := readIPCFrame(bytes.NewReader(data)); err == nil {
			t.Fatal("accepted invalid frame")
		}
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
