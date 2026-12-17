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
	var lastErr error
	started := time.Now()
	for index := 0; index < 10; index++ {
		pipe, err := open(index)
		if err != nil {
			continue
		}
		c, err := handshake(pipe, t.AppID)
		if err != nil {
			// Don't try a different account when the first desktop is restarting.
			// Once pinned, skip fast failures but bound slow handshakes.
			if t.pinned == "" && t.Username == "" || time.Since(started) > time.Second {
				return nil, err
			}
			lastErr = err
			continue
		}
		if t.matches(c.user) {
			t.pinned = c.user.ID
			c.user = account{}
			return c, nil
		}
		pipe.Close()
		lastErr = errors.New("selected Discord account unavailable, waiting for a matching desktop session")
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
