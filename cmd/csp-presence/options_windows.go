package main

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/config"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/tracker"
)

type options struct {
	config.Settings
	path, startup, project, appID  string
	preview, check                 bool
	checkDiscord                   bool
	duration, idleThreshold        time.Duration
	identity                       tracker.Identity
	history, sessions, to, confirm string
}

func parseOptions(args []string) (options, error) {
	o := options{Settings: config.Defaults()}
	fs := flag.NewFlagSet("csp-presence", flag.ContinueOnError)
	fs.StringVar(&o.path, "config", "", "TOML file (default %APPDATA%\\CSPPresence\\config.toml)")
	fs.BoolVar(&o.check, "check-config", false, "validate settings and exit without starting the watcher")
	fs.BoolVar(&o.checkDiscord, "check-discord", false, "check the Discord desktop connection without changing activity")
	fs.StringVar(&o.Discord.Username, "discord-user", "", "publish only to this Discord username")
	fs.StringVar(&o.startup, "startup", "", "apply, status or remove the current user's Windows login entry and exit")
	fs.StringVar(&o.appID, "discord-app-id", "", "Discord application ID (or set CSP_DISCORD_APP_ID)")
	fs.DurationVar(&o.duration, "duration", 0, "stop after a test interval, for example 16s (default waits for Ctrl+C)")
	fs.StringVar(&o.project, "project", "", "public project label in place of the document name")
	fs.BoolVar(&o.preview, "preview", false, "log local activity changes without Discord or history writes")
	fs.DurationVar(&o.idleThreshold, "idle-threshold", time.Duration(o.Activity.IdleMinutes)*time.Minute, "inactivity before a focused canvas becomes idle")
	fs.BoolVar(&o.Discord.Enabled, "discord", true, "publish Discord presence")
	fs.BoolVar(&o.Discord.ShowName, "show-document-name", false, "share canvas names on Discord")
	fs.BoolVar(&o.Discord.ShowTime, "show-project-time", false, "share Paint Work time when configured, otherwise locally tracked time")
	fs.BoolVar(&o.General.ExitOnClose, "exit-on-close", false, "wait for Paint and exit when it closes")
	fs.BoolVar(&o.General.Tray, "tray", o.General.Tray, "show watcher controls in the Windows notification area")
	fs.BoolVar(&o.General.TitleOCR, "title-ocr", false, "use Windows OCR on the focused Paint title bar")
	fs.BoolVar(&o.Tracking.Enabled, "tracking", true, "save canvas names and active time locally")
	fs.BoolVar(&o.Tracking.Unsaved, "track-unsaved", false, "include default names such as Illustration1 in history")
	fs.BoolVar(&o.Tracking.Private, "private-history", false, "pseudonymize new history and hide detected names on Discord by default")
	binding := fs.String("local-project", "", "assign a local ID to one display name, for example Sketch=client-a")
	fs.StringVar(&o.history, "history", "", "list, move or delete selected local sessions and exit")
	fs.StringVar(&o.sessions, "sessions", "", "comma-separated session IDs for a history change")
	fs.StringVar(&o.to, "to", "", "destination local project ID for -history move")
	fs.StringVar(&o.confirm, "confirm", "", "apply the exact change shown by a history preview")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() != 0 {
		return o, fmt.Errorf("unexpected argument, use -help for options")
	}
	if o.checkDiscord && (o.history != "" || o.check || o.preview || o.startup != "" || o.duration != 0) {
		return o, fmt.Errorf("run -check-discord separately from other commands")
	}
	if o.history != "" || o.sessions != "" || o.to != "" || o.confirm != "" {
		if o.history != "list" && o.history != "move" && o.history != "delete" {
			return o, fmt.Errorf("use -history list, move or delete")
		}
		if o.startup != "" || o.preview || o.check || o.duration != 0 || *binding != "" || o.project != "" {
			return o, fmt.Errorf("run history commands separately from the watcher")
		}
		if (o.history == "list" && (o.sessions != "" || o.confirm != "")) ||
			(o.history != "list" && o.sessions == "") || (o.history == "move") != (o.to != "") {
			return o, fmt.Errorf("list takes no selection, move needs -sessions and -to, delete needs only -sessions")
		}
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
	cfg.Discord.Logo = cmp.Or(cfg.Discord.Logo, defaultLogo)
	idle := time.Duration(cfg.Activity.IdleMinutes) * time.Minute
	userSpecified := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "idle-threshold":
			idle = o.idleThreshold
		case "discord":
			cfg.Discord.Enabled = o.Discord.Enabled
		case "discord-user":
			userSpecified = true
			cfg.Discord.Username = o.Discord.Username
		case "show-document-name":
			cfg.Discord.ShowName = o.Discord.ShowName
		case "show-project-time":
			cfg.Discord.ShowTime = o.Discord.ShowTime
		case "exit-on-close":
			cfg.General.ExitOnClose = o.General.ExitOnClose
		case "tray":
			cfg.General.Tray = o.General.Tray
		case "title-ocr":
			cfg.General.TitleOCR = o.General.TitleOCR
		case "tracking":
			cfg.Tracking.Enabled = o.Tracking.Enabled
		case "track-unsaved":
			cfg.Tracking.Unsaved = o.Tracking.Unsaved
		case "private-history":
			cfg.Tracking.Private = o.Tracking.Private
		}
	})
	if o.checkDiscord && !cfg.Discord.Enabled {
		return o, fmt.Errorf("Discord is disabled in the current settings")
	}
	if cfg.Discord.Username != "" || userSpecified {
		cfg.Discord.Username = strings.TrimPrefix(strings.TrimSpace(cfg.Discord.Username), "@")
		if cfg.Discord.Username == "" || strings.ContainsAny(cfg.Discord.Username, "@ \r\n\t") {
			return o, fmt.Errorf("use your Discord username without spaces, not a display name")
		}
	}
	o.Settings, o.idleThreshold = cfg, idle
	// Older configurations may have show_document_name enabled but rely on
	// private history suppressing it. Require a separate, explicit opt-in.
	if o.Tracking.Private && !o.Discord.AllowPrivateName {
		o.Discord.ShowName = false
	}
	o.identity, err = tracker.NewIdentity(cfg.Tracking.ProjectIDs, cfg.Tracking.DefaultPatterns)
	if err != nil {
		return o, err
	}
	if *binding != "" {
		if err = o.identity.Override(*binding); err != nil {
			return o, err
		}
	}
	if o.history != "" {
		return o, nil
	}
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
