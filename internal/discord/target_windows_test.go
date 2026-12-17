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
