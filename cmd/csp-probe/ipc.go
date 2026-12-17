package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

const (
	ipcOpcodeHandshake = 0
	ipcOpcodeFrame     = 1
	ipcOpcodeClose     = 2
	ipcOpcodePing      = 3
	ipcOpcodePong      = 4
	maxIPCFrameBytes   = 1 << 20
)

func readIPCFrame(r io.Reader) (uint32, []byte, error) {
	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	length := binary.LittleEndian.Uint32(header[4:])
	if length > maxIPCFrameBytes {
		return 0, nil, fmt.Errorf("IPC frame too large: %d bytes", length)
	}
	body := make([]byte, length)
	_, err := io.ReadFull(r, body)
	return binary.LittleEndian.Uint32(header[:4]), body, err
}

// A synchronous Windows pipe has no read deadline. Closing it cancels pending I/O.
func exchangeIPC(pipe io.ReadWriteCloser, opcode uint32, payload any, nonce string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	timer := time.AfterFunc(5*time.Second, func() { pipe.Close() })
	defer timer.Stop()

	if _, err := pipe.Write(encodeIPCFrame(opcode, raw)); err != nil {
		return err
	}
	for {
		op, body, err := readIPCFrame(pipe)
		if err != nil {
			return err
		}
		switch op {
		case ipcOpcodePing:
			if _, err := pipe.Write(encodeIPCFrame(ipcOpcodePong, body)); err != nil {
				return err
			}
			continue
		case ipcOpcodeClose:
			return fmt.Errorf("Discord closed the connection")
		case ipcOpcodeFrame:
			return checkReply(body, nonce)
		default:
			return fmt.Errorf("unexpected Discord opcode %d", op)
		}
	}
}

// READY contains account data. Never print raw IPC responses, even on errors.
func checkReply(body []byte, nonce string) error {
	var reply struct {
		Cmd   string
		Evt   string
		Nonce string
		Data  struct{ Code int }
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return fmt.Errorf("invalid Discord reply")
	}
	if reply.Evt == "ERROR" {
		return fmt.Errorf("Discord rejected request (code %d)", reply.Data.Code)
	}
	if nonce == "" {
		if reply.Cmd != "DISPATCH" || reply.Evt != "READY" {
			return fmt.Errorf("expected Discord READY event")
		}
	} else if reply.Cmd != "SET_ACTIVITY" || reply.Nonce != nonce || reply.Evt != "" {
		return fmt.Errorf("expected matching SET_ACTIVITY acknowledgement")
	}
	return nil
}
