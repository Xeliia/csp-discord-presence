// Package config loads the watcher's private, per-user settings.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type Settings struct {
	General struct {
		StartWithWindows bool   `toml:"start_with_windows"`
		Tray             bool   `toml:"tray"`
		ExitOnClose      bool   `toml:"exit_when_csp_closes"`
		LogLevel         string `toml:"log_level"`
		TitleOCR         bool   `toml:"title_ocr"`
	} `toml:"general"`
	Process struct {
		Names []string `toml:"executable_names"`
	} `toml:"process"`
	Discord struct {
		Enabled              bool   `toml:"enabled"`
		AppID                string `toml:"application_id"`
		Username             string `toml:"username"`
		ShowName             bool   `toml:"show_document_name"`
		AllowPrivateName     bool   `toml:"allow_name_with_private_history"`
		ShowDimensions       bool   `toml:"show_canvas_dimensions"`
		ShowDockedDimensions bool   `toml:"show_docked_dimensions"`
		ShowTime             bool   `toml:"show_project_time"`
		Logo                 string `toml:"csp_logo_asset_key"`
		Workspace            string `toml:"csp_workspace_asset_key"`
	} `toml:"discord"`
	Activity struct {
		IdleMinutes    int `toml:"idle_threshold_minutes"`
		PollSeconds    int `toml:"monitor_interval_seconds"`
		DormantSeconds int `toml:"dormant_interval_seconds"`
	} `toml:"activity"`
	Tracking struct {
		Private           bool              `toml:"private_history"`
		ProjectIDs        map[string]string `toml:"project_ids"`
		DefaultPatterns   []string          `toml:"default_name_patterns"`
		Enabled           bool              `toml:"enabled"`
		Background        bool              `toml:"count_background_time"`
		Idle              bool              `toml:"count_idle_time"`
		Unsaved           bool              `toml:"track_unsaved_documents"`
		CheckpointSeconds int               `toml:"checkpoint_interval_seconds"`
	} `toml:"tracking"`
}

func Defaults() Settings {
	var s Settings
	s.General.Tray = true
	s.General.LogLevel = "info"
	s.Process.Names = []string{"CLIPStudioPaint.exe"}
	s.Discord.Enabled = true
	s.Discord.ShowDimensions = true
	s.Activity.IdleMinutes = 5
	s.Activity.PollSeconds = 2
	s.Activity.DormantSeconds = 5
	s.Tracking.Enabled = true
	s.Tracking.CheckpointSeconds = 60
	return s
}

// Load allows a missing default file. An explicitly requested file must exist.
func Load(path string, required bool) (Settings, error) {
	s := Defaults()
	data, err := os.ReadFile(path)
	if !required && os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	meta, err := toml.Decode(string(data), &s)
	if err != nil {
		return s, fmt.Errorf("invalid TOML in %s: %w", path, err)
	}
	if keys := meta.Undecoded(); len(keys) > 0 {
		return s, fmt.Errorf("unknown setting %q in %s", keys[0], path)
	}
	return s, s.validate()
}

var assetKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func (s Settings) validate() error {
	switch strings.ToLower(s.General.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("general.log_level must be debug, info, warn or error")
	}
	if len(s.Process.Names) == 0 {
		return fmt.Errorf("process.executable_names cannot be empty")
	}
	for _, name := range s.Process.Names {
		if len(name) <= 4 || !strings.HasSuffix(strings.ToLower(name), ".exe") || strings.TrimSpace(name) != name ||
			strings.ContainsAny(name, "\\/:*?\"<>|\x00\r\n") || strings.EqualFold(name, "CLIPStudio.exe") {
			return fmt.Errorf("process.executable_names requires plain Paint .exe names, excluding the hub")
		}
	}
	for _, key := range []string{s.Discord.Logo, s.Discord.Workspace} {
		if key != "" && !assetKey.MatchString(key) {
			return fmt.Errorf("use a Discord asset key with letters, digits, underscores or hyphens")
		}
	}
	if s.Activity.IdleMinutes < 1 || s.Activity.IdleMinutes > 1440 {
		return fmt.Errorf("idle_threshold_minutes must be 1 through 1440")
	}
	if s.Activity.PollSeconds < 1 || s.Activity.PollSeconds > 60 {
		return fmt.Errorf("monitor_interval_seconds must be 1 through 60")
	}
	if s.Activity.DormantSeconds < 1 || s.Activity.DormantSeconds > 300 {
		return fmt.Errorf("dormant_interval_seconds must be 1 through 300")
	}
	if s.Tracking.CheckpointSeconds < 1 || s.Tracking.CheckpointSeconds > 3600 {
		return fmt.Errorf("checkpoint_interval_seconds must be 1 through 3600")
	}
	return nil
}

func (s Settings) Level() slog.Level {
	var level slog.Level
	_ = level.UnmarshalText([]byte(s.General.LogLevel)) // validated by Load
	return level
}
