//go:build windows

package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/activity"
	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
	"github.com/Xeliia/csp-discord-presence/internal/tracker"
	"golang.org/x/sys/windows"
)

// Optionally set at build time with -ldflags "-X main.defaultAppID=...".
var defaultAppID string

type options struct {
	project                          string
	showName, titleOCR               bool
	preview                          bool
	tracking, trackUnsaved, showTime bool
	idleThreshold                    time.Duration
}

func main() {
	appID := flag.String("discord-app-id", cmp.Or(os.Getenv("CSP_DISCORD_APP_ID"), defaultAppID), "Discord application ID (or set CSP_DISCORD_APP_ID)")
	duration := flag.Duration("duration", 0, "stop after a test interval, for example 16s (default waits for Ctrl+C)")
	var opts options
	flag.StringVar(&opts.project, "project", "", "public project label in place of the document name")
	flag.BoolVar(&opts.showName, "show-document-name", false, "share detected canvas display names on Discord")
	flag.BoolVar(&opts.titleOCR, "title-ocr", false, "use local Windows OCR on the focused Paint title bar for docked tabs")
	flag.BoolVar(&opts.preview, "preview", false, "log local activity changes without Discord or history writes")
	flag.BoolVar(&opts.tracking, "tracking", true, "save canvas display names and active time locally")
	flag.BoolVar(&opts.trackUnsaved, "track-unsaved", false, "include default canvas names such as Illustration1 in history")
	flag.BoolVar(&opts.showTime, "show-project-time", false, "share cumulative active time on Discord while drawing")
	flag.DurationVar(&opts.idleThreshold, "idle-threshold", app.DefaultIdleThreshold, "inactivity before a focused canvas becomes idle")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger, *appID, *duration, opts); err != nil {
		logger.Error("cannot start CSP Presence", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, appID string, duration time.Duration, opts options) error {
	name, err := windows.UTF16PtrFromString(`Local\CSPPresenceSingleton`)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		logger.Info("CSP Presence is already running")
		return nil
	}
	if err != nil {
		return fmt.Errorf("create singleton mutex: %w", err)
	}
	if !opts.preview {
		if id, err := strconv.ParseUint(appID, 10, 64); err != nil || id == 0 {
			return fmt.Errorf("supply a numeric Discord application ID via -discord-app-id or CSP_DISCORD_APP_ID")
		}
	}
	if opts.idleThreshold <= 0 {
		return fmt.Errorf("idle threshold must be positive")
	}
	if duration < 0 {
		return fmt.Errorf("duration must be non-negative")
	}
	if opts.project != "" && !document.ValidLabel(opts.project) {
		return fmt.Errorf("use a plain project label without paths or control characters")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	detector := document.WindowDetector{}
	if opts.titleOCR {
		logger.Info("local Paint title bar OCR enabled")
		detector.ReadTitle = new(document.TitleReader).Read
	}
	sampler := app.Sampler{
		Windows:   monitor.PaintWindows,
		Idle:      activity.IdleDuration,
		Documents: document.Resolver{Detector: detector},
	}
	runner := app.Runner{
		Log:           logger,
		Observe:       sampler.Observe,
		IdleThreshold: opts.idleThreshold,
		Preview:       opts.preview,
		Presenter:     discord.Presenter{Project: strings.TrimSpace(opts.project), ShowName: opts.showName, ShowProjectTime: opts.showTime},
		Publish: func(a discord.Activity) (app.Presence, error) {
			pipe, err := discord.OpenPipe()
			if err != nil {
				return nil, err
			}
			return discord.Publish(pipe, appID, a)
		},
	}
	if opts.tracking && !opts.preview {
		store, err := openHistory()
		if err != nil {
			logger.Warn("project tracking unavailable", "error", err)
		} else {
			defer store.Close()
			runner.Tracker = &tracker.Tracker{History: store, TrackUnsaved: opts.trackUnsaved}
		}
	}
	logger.Info("watching for Clip Studio Paint", "preview", opts.preview, "tracking", runner.Tracker != nil, "idle_threshold", opts.idleThreshold)
	runner.Run(ctx)
	return nil
}

func openHistory() (*storage.Store, error) {
	base, err := os.UserCacheDir() // %LOCALAPPDATA% on Windows
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, "CSPPresence")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return storage.Open(filepath.Join(dir, "history.db"))
}
