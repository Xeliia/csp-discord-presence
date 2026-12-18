package discord

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// Client owns a synchronous pipe. Its methods run sequentially on the watcher.
type Client struct {
	pipe *os.File
	user account
}

// Publish takes ownership of pipe, including on failure.
func Publish(pipe *os.File, appID string, activity Activity) (*Client, error) {
	c, err := handshake(pipe, appID)
	if err != nil {
		return nil, err
	}
	return c.publish(activity)
}

// Reading READY sends no activity. Close unmatched pipes directly, since
// Client.Close would send an unwanted clear to a different account.
func handshake(pipe *os.File, appID string) (*Client, error) {
	c := &Client{pipe: pipe}
	handshake := map[string]any{"v": 1, "client_id": appID}
	if err := c.request(ipcOpcodeHandshake, handshake, ""); err != nil {
		pipe.Close()
		return nil, fmt.Errorf("handshake: %w", err)
	}
	return c, nil
}

func (c *Client) publish(activity Activity) (*Client, error) {
	if err := c.Update(activity); err != nil {
		c.pipe.Close()
		return nil, fmt.Errorf("SET_ACTIVITY: %w", err)
	}
	return c, nil
}

func (c *Client) Update(a Activity) error {
	activity := map[string]any{"details": a.Details}
	if a.State != "" {
		activity["state"] = a.State
	}
	if a.Start > 0 {
		activity["timestamps"] = map[string]int64{"start": a.Start}
	}
	if a.Image != "" || a.SmallImage != "" {
		assets := make(map[string]string, 3)
		if a.Image != "" {
			assets["large_image"] = a.Image
		}
		if a.SmallImage != "" {
			assets["small_image"] = a.SmallImage
			if a.SmallText != "" {
				assets["small_text"] = a.SmallText
			}
		}
		activity["assets"] = assets
	}
	return c.setActivity(activity)
}

// Close clears the activity before closing the pipe.
func (c *Client) Close() error {
	defer c.pipe.Close()
	return c.setActivity(nil)
}

func (c *Client) setActivity(activity map[string]any) error {
	nonce := fmt.Sprintf("csp-%d", time.Now().UnixNano())
	return c.request(ipcOpcodeFrame, map[string]any{
		"cmd":   "SET_ACTIVITY",
		"nonce": nonce,
		"args":  map[string]any{"pid": os.Getpid(), "activity": activity},
	}, nonce)
}

func (c *Client) write(opcode uint32, body []byte) error {
	frame := encodeIPCFrame(opcode, body)
	n, err := c.pipe.Write(frame)
	if err == nil && n != len(frame) {
		return io.ErrShortWrite
	}
	return err
}

// Closing the pipe cancels I/O if the peer stops replying mid-frame.
func (c *Client) timeout() *time.Timer {
	return time.AfterFunc(5*time.Second, func() { c.pipe.Close() })
}

func (c *Client) request(opcode uint32, payload any, nonce string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	defer c.timeout().Stop()
	if err := c.write(opcode, raw); err != nil {
		return err
	}
	for {
		body, err := c.receive()
		if err != nil {
			return err
		}
		if body != nil {
			user, err := decodeReply(body, nonce)
			if opcode == ipcOpcodeHandshake && err == nil {
				c.user = user
			}
			return err
		}
	}
}

// A ping is answered inline and returns no command reply.
func (c *Client) receive() ([]byte, error) {
	op, body, err := readIPCFrame(c.pipe)
	if err != nil {
		return nil, err
	}
	switch op {
	case ipcOpcodePing:
		return nil, c.write(ipcOpcodePong, body)
	case ipcOpcodeFrame:
		return body, nil
	case ipcOpcodeClose:
		return nil, fmt.Errorf("Discord closed the connection")
	default:
		return nil, fmt.Errorf("unexpected Discord opcode %d", op)
	}
}
