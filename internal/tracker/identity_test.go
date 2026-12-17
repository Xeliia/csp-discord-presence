package tracker

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

func TestCanvasIdentity(t *testing.T) {
	p, err := NewIdentity(map[string]string{"Sketch": "poster", "Final": "poster"}, []string{"イラスト*"})
	if err != nil {
		t.Fatal(err)
	}
	tr := Tracker{Identity: p}
	key := func(name string) string { return tr.project(document.Result{Name: name}).Key }
	if key("Sketch") != "local:poster" || key("Final") != key("sketch") {
		t.Fatal("rename split")
	}
	if err := tr.Identity.Override("Sketch=Second"); err != nil || key("Sketch") != "local:second" || key("Final") != "local:poster" {
		t.Fatal(err)
	}
	if key("イラスト10") != "" {
		t.Fatal("localized default name recorded")
	}
	tr.TrackUnsaved = true
	old := key("イラスト10")
	if !strings.HasPrefix(old, "temp:") || key("イラスト10") != old {
		t.Fatal("unstable visit")
	}
	tr.ResetVisit()
	if key("イラスト10") == old || key("Final") != "local:poster" {
		t.Fatal("reused unsaved name")
	}
	if _, err := NewIdentity(map[string]string{"a": "one", "A": "two"}, nil); err == nil {
		t.Fatal("ambiguous mapping")
	}
	if _, err := NewIdentity(nil, []string{"["}); err == nil {
		t.Fatal("invalid glob")
	}
}

func TestPrivateHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, err := storage.ForWatcher(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	tr := Tracker{Identity: Identity{PrivateKey: bytes.Repeat([]byte{1}, 32)}, History: s}
	doc := document.Result{Name: "SecretTitle", Width: 123, Height: 456, Source: "caption"}
	original := tr.project(doc)
	if original.Width != 0 || original.Height != 0 || !strings.HasPrefix(original.Key, "private:") {
		t.Fatal(original)
	}
	start := time.Now()
	for i := 0; i < 2; i++ {
		now := start.Add(time.Duration(i) * time.Hour)
		if got, err := tr.Record(now, doc, true); err != nil || got != time.Duration(i)*time.Second {
			t.Fatal(got, err)
		}
		if _, err := tr.Record(now.Add(time.Second), doc, false); err != nil {
			t.Fatal(err)
		}
		if err := tr.Stop(); err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob(path + "*")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil || bytes.Contains(bytes.ToLower(data), []byte("secrettitle")) {
			t.Fatal("title found or unreadable history", err)
		}
	}
	tr.Identity.PrivateKey[0]++
	if tr.project(doc).Key == original.Key {
		t.Fatal("different keys matched")
	}
}
