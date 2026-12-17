package discord

import (
	"errors"
	"os"
	"strings"
	"time"
)

// Target belongs to one watcher. Windows pipe numbers can be reassigned on
// restart. Pin the Discord user ID from READY in memory, never the pipe index.
type Target struct {
	AppID, Username string
	pinned          string
}

func (t *Target) matches(user account) bool {
	if user.ID == "" {
		return false
	}
	if t.pinned != "" {
		return user.ID == t.pinned
	}
	return t.Username == "" || strings.EqualFold(t.Username, user.Username)
}

func (t *Target) connect(open func(int) (*os.File, error)) (*Client, error) {
	// A suspended Discord session can accept a pipe but never send READY.
	// Give the lowest available pipe a head start, then try remaining pipes
	// without waiting for each five-second timeout. Only the winner publishes.
	type result struct {
		client *Client
		err    error
	}
	results := make(chan result)
	done := make(chan struct{})
	defer close(done)
	appID := t.AppID
	probe := func(pipe *os.File) {
		c, err := handshake(pipe, appID)
		select {
		case results <- result{c, err}:
		case <-done:
			pipe.Close()
		}
	}
	var next, pending int
	var lastErr error
	var stagger <-chan time.Time
	for next < 10 || pending > 0 {
		if stagger == nil {
			for next < 10 {
				pipe, err := open(next)
				next++
				if err != nil {
					continue
				}
				go probe(pipe)
				pending++
				if next < 10 {
					stagger = time.After(250 * time.Millisecond)
				}
				break
			}
		}
		if pending == 0 {
			break
		}
		select {
		case <-stagger:
			stagger = nil
		case r := <-results:
			pending--
			stagger = nil
			if r.err != nil {
				lastErr = r.err
				continue
			}
			c := r.client
			if t.matches(c.user) {
				t.pinned = c.user.ID
				c.user = account{}
				return c, nil
			}
			c.pipe.Close()
			lastErr = errors.New("selected Discord account unavailable, waiting for a matching desktop session")
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("cannot open a Discord connection, check Discord desktop")
}

func (t *Target) Publish(a Activity) (*Client, error) {
	c, err := t.connect(openPipe)
	if err != nil {
		return nil, err
	}
	return c.publish(a)
}

// Check is safe alongside the watcher. Never issue SET_ACTIVITY, even a clear.
func (t *Target) Check() error {
	c, err := t.connect(openPipe)
	if err != nil {
		return err
	}
	return c.pipe.Close()
}
