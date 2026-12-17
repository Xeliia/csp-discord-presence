package main

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/config"
	"github.com/Xeliia/csp-discord-presence/internal/document"
)

type options struct {
	config.Settings
	path, startup, project, appID string
	preview, check                bool
	duration, idleThreshold       time.Duration
}

func parseOptions(args []string) (options, error) {
	o := options{Settings: config.Defaults()}
	fs := flag.NewFlagSet("csp-presence", flag.ContinueOnError)
	fs.StringVar(&o.path, "config", "", "TOML file (default %APPDATA%\\CSPPresence\\config.toml)")
	fs.BoolVar(&o.check, "check-config", false, "validate settings and exit without starting the watcher")
	fs.StringVar(&o.startup, "startup", "", "apply, status or remove the current user's Windows login entry and exit")
	fs.StringVar(&o.appID, "discord-app-id", "", "Discord application ID (or set CSP_DISCORD_APP_ID)")
	fs.DurationVar(&o.duration, "duration", 0, "stop after a test interval, for example 16s (default waits for Ctrl+C)")
	fs.StringVar(&o.project, "project", "", "public project label in place of the document name")
	fs.BoolVar(&o.preview, "preview", false, "log local activity changes without Discord or history writes")
	fs.DurationVar(&o.idleThreshold, "idle-threshold", time.Duration(o.Activity.IdleMinutes)*time.Minute, "inactivity before a focused canvas becomes idle")
	fs.BoolVar(&o.Discord.Enabled, "discord", true, "publish Discord presence")
	fs.BoolVar(&o.Discord.ShowName, "show-document-name", false, "share canvas names on Discord")
	fs.BoolVar(&o.Discord.ShowTime, "show-project-time", false, "share cumulative project time on Discord")
	fs.BoolVar(&o.General.ExitOnClose, "exit-on-close", false, "wait for Paint and exit when it closes")
	fs.BoolVar(&o.General.TitleOCR, "title-ocr", false, "use Windows OCR on the focused Paint title bar")
	fs.BoolVar(&o.Tracking.Enabled, "tracking", true, "save canvas names and active time locally")
	fs.BoolVar(&o.Tracking.Unsaved, "track-unsaved", false, "include default names such as Illustration1 in history")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument, use -help for options")
	}
	if o.startup != "" {
		if o.startup != "apply" && o.startup != "status" && o.startup != "remove" {
			return o, fmt.Errorf("-startup must be apply, status or remove")
		}
		allowed := 1
		if o.startup == "apply" && o.path != "" {
			allowed++
		}
		if fs.NFlag() != allowed {
			return o, fmt.Errorf("startup accepts only -startup apply [-config path], -startup status or -startup remove")
		}
		if o.startup != "apply" {
			return o, nil
		} // removal works even with a broken config
	}
	explicit := o.path != ""
	if !explicit {
		base, err := os.UserConfigDir()
		if err != nil {
			return o, err
		}
		o.path = filepath.Join(base, "CSPPresence", "config.toml")
	}
	path, err := filepath.Abs(o.path)
	if err != nil {
		return o, err
	}
	o.path = path
	cfg, err := config.Load(path, explicit || o.startup == "apply")
	if err != nil {
		return o, err
	}
	// Only explicitly supplied flags override the file, including explicit false.
	o.appID = cmp.Or(o.appID, os.Getenv("CSP_DISCORD_APP_ID"), cfg.Discord.AppID, defaultAppID)
	idle := time.Duration(cfg.Activity.IdleMinutes) * time.Minute
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "idle-threshold":
			idle = o.idleThreshold
		case "discord":
			cfg.Discord.Enabled = o.Discord.Enabled
		case "show-document-name":
			cfg.Discord.ShowName = o.Discord.ShowName
		case "show-project-time":
			cfg.Discord.ShowTime = o.Discord.ShowTime
		case "exit-on-close":
			cfg.General.ExitOnClose = o.General.ExitOnClose
		case "title-ocr":
			cfg.General.TitleOCR = o.General.TitleOCR
		case "tracking":
			cfg.Tracking.Enabled = o.Tracking.Enabled
		case "track-unsaved":
			cfg.Tracking.Unsaved = o.Tracking.Unsaved
		}
	})
	o.Settings, o.idleThreshold = cfg, idle
	if o.startup == "apply" && !o.General.StartWithWindows {
		return o, nil
	}
	if o.Discord.Enabled && !o.preview {
		if id, err := strconv.ParseUint(o.appID, 10, 64); err != nil || id == 0 {
			return o, fmt.Errorf("set a numeric Discord application ID in config.toml, CSP_DISCORD_APP_ID or -discord-app-id")
		}
	}
	if o.idleThreshold <= 0 {
		return o, fmt.Errorf("idle threshold must be positive")
	}
	if o.duration < 0 {
		return o, fmt.Errorf("duration must be non-negative")
	}
	if o.project != "" && !document.ValidLabel(o.project) {
		return o, fmt.Errorf("use a plain project label without paths or control characters")
	}
	return o, nil
}
