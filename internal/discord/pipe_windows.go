//go:build windows

package discord

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var peekNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")

// Poll checks for a disconnect or ping without sending a presence update.
// A blocking read would prevent the next write on this synchronous handle.
// On error the connection is discarded.
func (c *Client) Poll() error {
	var available uint32
	ok, _, err := peekNamedPipe.Call(c.pipe.Fd(), 0, 0, 0, uintptr(unsafe.Pointer(&available)), 0)
	if ok == 0 {
		c.pipe.Close()
		return err
	}
	if available == 0 {
		return nil
	}
	defer c.timeout().Stop()
	if _, err := c.receive(); err != nil {
		c.pipe.Close()
		return err
	}
	return nil
}

func OpenPipe() (*os.File, error) {
	for i := 0; i < 10; i++ {
		if pipe, err := openPipe(i); err == nil {
			return pipe, nil
		}
	}
	return nil, fmt.Errorf("cannot open discord-ipc-0..9 (is Discord desktop running?)")
}

func openPipe(index int) (*os.File, error) {
	path := fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, index)
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}
