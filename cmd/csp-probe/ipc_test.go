package main

import (
	"bytes"
	"encoding/binary"
	"io"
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
			err := checkReply([]byte(tc.body), tc.nonce)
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

type testPipe struct {
	io.Reader
	io.Writer
}

func (testPipe) Close() error { return nil }

func TestExchangeIPCHandlesPing(t *testing.T) {
	in := bytes.NewBuffer(encodeIPCFrame(ipcOpcodePing, []byte("echo")))
	in.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(`{"cmd":"DISPATCH","evt":"READY"}`)))
	var out bytes.Buffer
	if err := exchangeIPC(testPipe{in, &out}, ipcOpcodeHandshake, map[string]int{"v": 1}, ""); err != nil {
		t.Fatal(err)
	}
	want := append(encodeIPCFrame(ipcOpcodeHandshake, []byte(`{"v":1}`)), encodeIPCFrame(ipcOpcodePong, []byte("echo"))...)
	if !bytes.Equal(out.Bytes(), want) {
		t.Errorf("unexpected frames: %q", out.Bytes())
	}
}
