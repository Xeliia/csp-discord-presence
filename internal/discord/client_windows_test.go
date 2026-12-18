package discord

import (
	"encoding/json"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"golang.org/x/sys/windows"
)

var nextTestPipe atomic.Uint64

// Use a real synchronous Windows duplex pipe, isolated from Discord.
func testPipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	path := fmt.Sprintf(`\\.\pipe\csp-test-%d-%d`, os.Getpid(), nextTestPipe.Add(1))
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateNamedPipe(ptr, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 4096, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(h), path)
	t.Cleanup(func() { server.Close() })
	client, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return server, client
}

func TestPublishAndClear(t *testing.T) {
	server, pipe := testPipe(t)
	limit := time.AfterFunc(3*time.Second, func() { server.Close() })
	defer limit.Stop()
	result := make(chan error, 1)
	pinged := make(chan struct{})
	go func() {
		presenter := Presenter{Logo: "csp_logo"}
		activity := presenter.Activity(monitor.StateDrawing, document.Result{Name: "Private drawing"}, time.Unix(1700000000, 0), new(time.Hour))
		c, err := Publish(pipe, "123", activity)
		if err == nil {
			select {
			case <-pinged:
				if err = c.Poll(); err == nil {
					if err = c.Update(Activity{Details: "In Clip Studio Paint", State: "Idle / AFK"}); err == nil {
						err = c.Close()
					}
				}
			case <-time.After(3 * time.Second):
				err = fmt.Errorf("missing test ping")
			}
		}
		result <- err
	}()
	read := func(want uint32) []byte {
		t.Helper()
		op, b, err := readIPCFrame(server)
		if err != nil || op != want {
			t.Fatalf("opcode %d, want %d, err %v", op, want, err)
		}
		return b
	}
	send := func(op uint32, s string) {
		t.Helper()
		if _, err := server.Write(encodeIPCFrame(op, []byte(s))); err != nil {
			t.Fatal(err)
		}
	}
	if body := string(read(ipcOpcodeHandshake)); body != `{"client_id":"123","v":1}` {
		t.Fatal(body)
	}
	send(ipcOpcodeFrame, `{"cmd":"DISPATCH","evt":"READY"}`)
	for i, want := range []string{`{"assets":{"large_image":"csp_logo"},"details":"Currently Drawing","timestamps":{"start":1700000000}}`, `{"details":"In Clip Studio Paint","state":"Idle / AFK"}`, "null"} {
		var req struct {
			Cmd, Nonce string
			Args       struct {
				PID      int
				Activity json.RawMessage
			}
		}
		if err := json.Unmarshal(read(ipcOpcodeFrame), &req); err != nil {
			t.Fatal(err)
		}
		if req.Cmd != "SET_ACTIVITY" || req.Nonce == "" || req.Args.PID != os.Getpid() || string(req.Args.Activity) != want {
			t.Fatalf("incorrect activity request: %+v", req)
		}
		send(ipcOpcodeFrame, fmt.Sprintf(`{"cmd":"SET_ACTIVITY","nonce":%q}`, req.Nonce))
		if i == 0 {
			send(ipcOpcodePing, "echo")
			close(pinged)
			if got := string(read(ipcOpcodePong)); got != "echo" {
				t.Fatal(got)
			}
		}
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("client did not stop after clear")
	}
}

func TestPollDetectsClosedPipe(t *testing.T) {
	server, pipe := testPipe(t)
	c := &Client{pipe: pipe}
	if err := c.Poll(); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := c.Poll(); err == nil {
		t.Fatal("missed disconnect")
	}
}

func TestPublishSmallImageAssets(t *testing.T) {
	server, pipe := testPipe(t)
	limit := time.AfterFunc(3*time.Second, func() { server.Close() })
	defer limit.Stop()

	done := make(chan error, 1)
	go func() {
		a := Activity{
			Details:    "Drawing: Study",
			Image:      "https://example.supabase.co/storage/v1/object/public/csp-previews/abc.png",
			SmallImage: "csp_logo",
			SmallText:  "Clip Studio Paint",
		}
		c, err := Publish(pipe, "123", a)
		if err == nil {
			err = c.Close()
		}
		done <- err
	}()

	op, _, err := readIPCFrame(server)
	if err != nil || op != ipcOpcodeHandshake {
		t.Fatalf("expected handshake, got op=%d err=%v", op, err)
	}
	if _, err := server.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(`{"cmd":"DISPATCH","evt":"READY"}`))); err != nil {
		t.Fatal(err)
	}

	op, raw, err := readIPCFrame(server)
	if err != nil || op != ipcOpcodeFrame {
		t.Fatalf("expected SET_ACTIVITY frame, got op=%d err=%v", op, err)
	}
	var req struct {
		Nonce string
		Args  struct {
			Activity struct {
				Details string
				Assets  map[string]string
			}
		}
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	wantAssets := map[string]string{
		"large_image": "https://example.supabase.co/storage/v1/object/public/csp-previews/abc.png",
		"small_image": "csp_logo",
		"small_text":  "Clip Studio Paint",
	}
	for k, v := range wantAssets {
		if req.Args.Activity.Assets[k] != v {
			t.Fatalf("asset %q = %q, want %q", k, req.Args.Activity.Assets[k], v)
		}
	}
	if _, err := server.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(fmt.Sprintf(`{"cmd":"SET_ACTIVITY","nonce":%q}`, req.Nonce)))); err != nil {
		t.Fatal(err)
	}
	op, raw, err = readIPCFrame(server)
	if err != nil || op != ipcOpcodeFrame {
		t.Fatalf("expected clear frame, got op=%d err=%v", op, err)
	}
	var clr struct{ Nonce string }
	_ = json.Unmarshal(raw, &clr)
	_, _ = server.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(fmt.Sprintf(`{"cmd":"SET_ACTIVITY","nonce":%q}`, clr.Nonce))))

	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
