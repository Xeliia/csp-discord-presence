package discord

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// Exercise real local pipes. A mismatched account must get only the handshake,
// never SET_ACTIVITY, including a clear.
func TestTargetSelection(t *testing.T) {
	target := Target{AppID: "123", Username: "artist"}
	for _, test := range []struct {
		users []account
		want  int
	}{
		{[]account{{"10", "other"}, {"11", "Artist"}}, 1},
		{[]account{{"11", "renamed"}, {"10", "other"}}, 0},
		{[]account{{"12", "artist"}, {"", "artist"}}, -1},
	} {
		type peer struct{ server, client *os.File }
		var peers []peer
		for range test.users {
			server, client := testPipe(t)
			peers = append(peers, peer{server, client})
		}
		opened := make(chan int, 10)
		result := make(chan error, 1)
		go func() {
			c, err := target.connect(func(index int) (*os.File, error) {
				if index >= len(peers) {
					return nil, os.ErrNotExist
				}
				opened <- index
				return peers[index].client, nil
			})
			if err == nil {
				err = c.pipe.Close()
			}
			result <- err
		}()
		for i, user := range test.users {
			select {
			case n := <-opened:
				if n != i {
					t.Fatal("wrong pipe", n)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("timed out selecting account")
			}
			server := peers[i].server
			op, _, err := readIPCFrame(server)
			if err != nil || op != ipcOpcodeHandshake {
				t.Fatal("handshake", op, err)
			}
			reply := fmt.Sprintf(`{"cmd":"DISPATCH","evt":"READY","data":{"user":{"id":%q,"username":%q}}}`, user.ID, user.Username)
			if _, err = server.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(reply))); err != nil {
				t.Fatal(err)
			}
			if i == test.want {
				break
			}
		}
		select {
		case err := <-result:
			if (err == nil) != (test.want >= 0) || err != nil && strings.Contains(err.Error(), "artist") {
				t.Fatal("bad selection or account leak", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("connect did not finish")
		}
		if target.pinned != "11" || len(opened) > 0 {
			t.Fatal("failed to retain account")
		}
		for i, p := range peers {
			if test.want >= 0 && i > test.want {
				break
			}
			if _, _, err := readIPCFrame(p.server); !errors.Is(err, io.EOF) {
				t.Fatal("unexpected data after READY", err)
			}
		}
	}
}

func TestAutomaticAccount(t *testing.T) {
	target := Target{}
	if !target.matches(account{ID: "1"}) || target.matches(account{}) {
		t.Fatal("expected an identifiable user")
	}
	target.pinned = "1"
	if target.matches(account{ID: "2"}) {
		t.Fatal("switched accounts")
	}
}

func TestSlowDiscordHandshake(t *testing.T) {
	// No READY on pipe zero until after the second pipe has been selected.
	slowServer, slow := testPipe(t)
	fastServer, fast := testPipe(t)
	target := Target{}
	result := make(chan error, 1)
	go func() {
		c, err := target.connect(func(index int) (*os.File, error) {
			switch index {
			case 0:
				return slow, nil
			case 1:
				return fast, nil
			default:
				return nil, os.ErrNotExist
			}
		})
		if err == nil {
			err = c.pipe.Close()
		}
		result <- err
	}()
	guard := time.AfterFunc(3*time.Second, func() { slowServer.Close(); fastServer.Close() })
	defer guard.Stop()
	for _, server := range []*os.File{slowServer, fastServer} {
		if op, _, err := readIPCFrame(server); err != nil || op != ipcOpcodeHandshake {
			t.Fatal("missing handshake", op, err)
		}
	}
	ready := func(server *os.File, id string) {
		frame := fmt.Sprintf(`{"cmd":"DISPATCH","evt":"READY","data":{"user":{"id":%q}}}`, id)
		if _, err := server.Write(encodeIPCFrame(ipcOpcodeFrame, []byte(frame))); err != nil {
			t.Fatal(err)
		}
	}
	ready(fastServer, "42")
	select {
	case err := <-result:
		if err != nil || target.pinned != "42" {
			t.Fatal("wrong account", err)
		}
	case <-time.After(time.Second):
		t.Fatal("waited for a stalled Discord connection")
	}
	ready(slowServer, "99")
	if _, _, err := readIPCFrame(slowServer); !errors.Is(err, io.EOF) {
		t.Fatal("late reply got activity or a clear", err)
	}
	if target.pinned != "42" {
		t.Fatal("late reply changed accounts")
	}
}
