package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultsAndExample(t *testing.T) {
	s, err := Load("../../config.example.toml", true)
	if err != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatal(s, err)
	}
	if s.General.StartWithWindows || s.Discord.ShowName || s.Discord.ShowTime || s.General.TitleOCR {
		t.Fatal("unsafe defaults")
	}
	path := filepath.Join(t.TempDir(), "missing.toml")
	if _, err := Load(path, true); err == nil {
		t.Fatal("ignored missing requested file")
	}
	if got, err := Load(path, false); err != nil || !reflect.DeepEqual(got, s) {
		t.Fatal(got, err)
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	load := func(text string) (Settings, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return Load(path, true)
	}
	got, err := load("[general]\nlog_level='WARN'\n[discord]\nenabled=false\n[process]\nexecutable_names=['Paint2.exe']")
	if err != nil || got.Discord.Enabled || got.Level() != slog.LevelWarn || !got.Tracking.Enabled || !reflect.DeepEqual(got.Process.Names, []string{"Paint2.exe"}) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{
		"[bad", "discord.enabeld=false", "tracking.enabled=2", "general.log_level='no'",
		"process.executable_names=[]", "process.executable_names=['ClipStudio.exe']",
		"process.executable_names=['X:/CSP.exe']", "activity.idle_threshold_minutes=0",
		"activity.monitor_interval_seconds=-2", "activity.dormant_interval_seconds=301",
		"tracking.checkpoint_interval_seconds=4000", "discord.csp_logo_asset_key='https://example.com/file'",
	} {
		if _, err := load(bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.toml")

	custom := Defaults()
	custom.General.TitleOCR = true
	custom.General.LogLevel = "debug"
	custom.Discord.ShowName = true
	custom.Discord.ShowTime = true
	custom.Discord.Logo = "csp_logo"
	custom.Discord.Username = "xeliia"
	custom.Activity.IdleMinutes = 10
	custom.Tracking.Private = true
	custom.Tracking.DefaultPatterns = []string{"イラスト*", "Untitled*"}
	custom.Tracking.ProjectIDs = map[string]string{"Sketch": "poster-01"}

	if err := Save(path, custom); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	got, err := Load(path, true)
	if err != nil {
		t.Fatalf("Load after Save failed: %v", err)
	}
	if !reflect.DeepEqual(got, custom) {
		t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", got, custom)
	}

	// Invalid settings must fail without creating or overwriting a file.
	badPath := filepath.Join(dir, "bad.toml")
	bad := Defaults()
	bad.Activity.IdleMinutes = 0
	if err := Save(badPath, bad); err == nil {
		t.Fatal("expected Save error for invalid settings")
	}
	if _, err := os.Stat(badPath); !os.IsNotExist(err) {
		t.Fatalf("invalid config should not be written, stat err = %v", err)
	}
}
