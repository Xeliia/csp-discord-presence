package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/storage"
)

func TestHistoryCLI(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("CSP_DISCORD_APP_ID", "invalid")
	s, err := openHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	key, err := historyKey(true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := historyKey(false)
	if err != nil || len(key) != 32 || !bytes.Equal(key, again) {
		t.Fatal("key mismatch", err)
	}
	now := time.Now()
	session, err := s.Begin(storage.Project{Key: "name:old", Name: "Sensitive"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(session.ID, 5*time.Second, now.Add(5*time.Second), true); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	runHistory := func(args ...string) string {
		t.Helper()
		o, err := parseOptions(args)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := manageHistory(&out, o); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if out := runHistory("-history", "list", "-private-history"); strings.Contains(out, "Sensitive") || !strings.Contains(out, "5s") {
		t.Fatal(out)
	}
	args := []string{"-history", "move", "-sessions", "1", "-to", "poster", "-private-history"}
	preview := runHistory(args...)
	_, token, found := strings.Cut(preview, "-confirm ")
	if !found || strings.Contains(preview, "Sensitive") || strings.Contains(preview, "poster") {
		t.Fatal(preview)
	}
	if out := runHistory("-history", "list"); !strings.Contains(out, "Sensitive") {
		t.Fatal("preview changed data", out)
	}
	if out := runHistory(append(args, "-confirm", strings.TrimSpace(token))...); !strings.Contains(out, "Applied") {
		t.Fatal(out)
	}
	if out := runHistory("-history", "list"); strings.Contains(out, "Sensitive") || !strings.Contains(out, "Private ") {
		t.Fatal(out)
	}
	if err := os.WriteFile(filepath.Join(base, "CSPPresence", "history.key"), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = historyKey(true); err == nil {
		t.Fatal("silently replaced damaged key")
	}
}

func TestListProjectTotals(t *testing.T) {
	base := t.TempDir()
	t.Setenv("LOCALAPPDATA", base)
	t.Setenv("APPDATA", base)
	s, err := openHistory()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, name := range []string{"Study", "Other", "Study"} {
		start := time.Date(2026, 12, 10+i, 15, 0, 0, 0, time.Local)
		elapsed := time.Duration(i+1) * time.Minute
		row, err := s.Begin(storage.Project{Key: "name:" + name, Name: name}, start)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save(row.ID, elapsed, start.Add(elapsed), true); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"-history", "list", "-private-history"})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := manageHistory(&out, o); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if !strings.Contains(text, "Project total") || strings.Count(text, "4m0s") != 2 || strings.Contains(text, "Study") || strings.Contains(text, "Other") {
		t.Fatal(text)
	}
}

func TestIdentityOptions(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	path := filepath.Join(base, "settings.toml")
	if err := os.WriteFile(path, []byte(`[tracking]
private_history = true
project_ids = { "Study" = "a", "Poster" = "a" }
default_name_patterns = ["無題*"]
`), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"-config", path, "-local-project", "Study=b", "-show-document-name", "-preview"})
	if err != nil || !o.Tracking.Private || o.Discord.ShowName || o.Tracking.ProjectIDs["Study"] != "a" {
		t.Fatal("private configuration", err)
	}
	for _, args := range [][]string{
		{"-history", "delete"}, {"-history", "delete", "-sessions", "1", "-preview"}, {"-history", "list", "-confirm", "xyz"},
		{"-history", "move", "-sessions", "1"}, {"-sessions", "1"}, {"-history", "bad"}, {"-local-project", "missing", "-preview"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Fatal("accepted", args)
		}
	}
}
