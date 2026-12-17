package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOverrideSettings(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("CSP_DISCORD_APP_ID", "")
	dir := filepath.Join(base, "CSPPresence")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`
[discord]
application_id = "123"
show_document_name = true
[general]
title_ocr = true
start_with_windows = true
[activity]
idle_threshold_minutes = 10
[tracking]
enabled = false
`), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions(nil)
	if err != nil || o.appID != "123" || !o.Discord.ShowName || !o.General.TitleOCR || o.idleThreshold != 10*time.Minute || o.Tracking.Enabled || o.startup != "" {
		t.Fatal("file settings", err)
	}
	t.Setenv("CSP_DISCORD_APP_ID", "456")
	o, err = parseOptions([]string{"-config", path, "-show-document-name=false", "-title-ocr=false", "-tracking", "--exit-on-close", "-idle-threshold", "8s"})
	if err != nil || o.appID != "456" || o.Discord.ShowName || o.General.TitleOCR || !o.Tracking.Enabled || !o.General.ExitOnClose || o.idleThreshold != 8*time.Second {
		t.Fatal("overrides", err)
	}
	o, err = parseOptions([]string{"-discord-app-id", "789"})
	if err != nil || o.appID != "789" {
		t.Fatal("CLI ID", err)
	}
	o, err = parseOptions([]string{"-startup", "apply"})
	if err != nil || o.path != path || !o.General.StartWithWindows {
		t.Fatal("startup config", err)
	}
}

func TestOptInNameWithPrivateHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	for _, tc := range []struct {
		settings string
		want     bool
	}{
		{"show_document_name = true", false},
		{"allow_name_with_private_history = true", false},
		{"show_document_name = true\nallow_name_with_private_history = true", true},
	} {
		settings := "[tracking]\nprivate_history = true\n[discord]\nshow_project_time = true\nshow_docked_dimensions = true\n" + tc.settings
		if err := os.WriteFile(path, []byte(settings), 0600); err != nil {
			t.Fatal(err)
		}
		o, err := parseOptions([]string{"-preview", "-config", path})
		if err != nil || !o.Tracking.Private || !o.Discord.ShowTime || !o.Discord.ShowDockedDimensions || o.Discord.ShowName != tc.want {
			t.Fatal("incorrect privacy options", err)
		}
		o, err = parseOptions([]string{"-preview", "-config", path, "-show-document-name=false"})
		if err != nil || o.Discord.ShowName {
			t.Fatal("explicit opt-out ignored", err)
		}
	}
}

func TestInvalidOptions(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("CSP_DISCORD_APP_ID", "bad-id")
	for _, args := range [][]string{
		{}, {"-config", "missing.toml", "-preview"}, {"-preview", "-duration=-1s"}, {"-preview", "-idle-threshold=0"},
		{"-preview", "-project", "C:/private.clip"}, {"-startup", "apply"}, {"-startup", "remove", "-preview"}, {"-startup", "invalid"},
		{"-discord=false", "unexpected"},
	} {
		if _, err := parseOptions(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	for _, arg := range []string{"-startup=remove", "-startup=status", "-discord=false", "-preview"} {
		if _, err := parseOptions([]string{arg}); err != nil {
			t.Fatal(arg, err)
		}
	}
}

func TestTrayOptions(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("CSP_DISCORD_APP_ID", "123")
	path := filepath.Join(base, "tray.toml")
	if err := os.WriteFile(path, []byte("[general]\ntray = true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"-tray=false"}, false},
		{[]string{"-tray"}, true},
		{[]string{"-config", path}, true},
		{[]string{"-config", path, "-tray=false"}, false},
	} {
		o, err := parseOptions(tc.args)
		if err != nil || o.General.Tray != tc.want {
			t.Errorf("%v: tray=%v, err=%v", tc.args, o.General.Tray, err)
		}
	}
}

func TestDiscordTarget(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	t.Setenv("CSP_DISCORD_APP_ID", "123")
	path := filepath.Join(base, "profiles.toml")
	if err := os.WriteFile(path, []byte("[discord]\nusername = 'artist'\n[general]\ntray = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	o, err := parseOptions([]string{"-config", path})
	if err != nil || o.Discord.Username != "artist" || o.General.Tray {
		t.Fatal("settings", err)
	}
	o, err = parseOptions([]string{"-config", path, "-discord-user", "@other", "-check-discord", "-tray"})
	if err != nil || !o.checkDiscord || o.Discord.Username != "other" || !o.General.Tray {
		t.Fatal("override", err)
	}
	for _, args := range [][]string{{"-check-discord", "-preview"}, {"-check-discord", "-discord=false"}, {"-discord-user", "@"}, {"-discord-user", ""}, {"-discord-user", "Display Name"}} {
		if _, err := parseOptions(args); err == nil {
			t.Fatal("accepted", args)
		}
	}
}
