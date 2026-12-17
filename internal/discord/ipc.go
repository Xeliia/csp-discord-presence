package discord

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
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

// READY contains account data. Never print raw IPC responses, even on errors.
type account struct{ ID, Username string }

func decodeReply(body []byte, nonce string) (account, error) {
	var reply struct {
		Cmd   string
		Evt   string
		Nonce string
		Data  struct {
			Code int
			User account
		}
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return account{}, fmt.Errorf("invalid Discord reply")
	}
	if reply.Evt == "ERROR" {
		return account{}, fmt.Errorf("Discord rejected request (code %d)", reply.Data.Code)
	}
	if nonce == "" {
		if reply.Cmd != "DISPATCH" || reply.Evt != "READY" {
			return account{}, fmt.Errorf("expected Discord READY event")
		}
	} else if reply.Cmd != "SET_ACTIVITY" || reply.Nonce != nonce || reply.Evt != "" {
		return account{}, fmt.Errorf("expected matching SET_ACTIVITY acknowledgement")
	}
	return reply.Data.User, nil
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
