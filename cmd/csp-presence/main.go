//go:build windows

package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest none --icon ../../assets/csp_logo.png --out rsrc

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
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

func main() {
	opts, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		switch {
		case opts.startup != "":
			err = manageStartup(opts)
		case opts.check:
			fmt.Println("Configuration valid. Watcher not started.")
		default:
			level := opts.Level()
			if opts.preview {
				level = slog.LevelInfo
			}
			logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
			err = run(logger, opts)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "CSP Presence:", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, opts options) error {
	name, err := windows.UTF16PtrFromString(`Local\CSPPresenceSingleton`)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		if opts.history != "" {
			return errors.New("stop the watcher with Ctrl+C before managing history")
		}
		logger.Info("CSP Presence is already running")
		return nil
	}
	if err != nil {
		return fmt.Errorf("create singleton mutex: %w", err)
	}
	if opts.history != "" {
		return manageHistory(os.Stdout, opts)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if opts.duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.duration)
		defer cancel()
	}
	detector := document.WindowDetector{}
	if opts.General.TitleOCR {
		logger.Info("local Paint title bar OCR enabled")
		detector.ReadTitle = new(document.TitleReader).Read
	}
	sampler := app.Sampler{
		Windows:   func() (monitor.Snapshot, error) { return monitor.PaintWindows(opts.Process.Names) },
		Idle:      activity.IdleDuration,
		Documents: document.Resolver{Detector: detector, PollInterval: time.Duration(opts.Activity.PollSeconds) * time.Second},
	}
	runner := app.Runner{
		Log:             logger,
		Observe:         sampler.Observe,
		IdleThreshold:   opts.idleThreshold,
		Preview:         opts.preview,
		ExitOnClose:     opts.General.ExitOnClose,
		PollInterval:    time.Duration(opts.Activity.PollSeconds) * time.Second,
		DormantInterval: time.Duration(opts.Activity.DormantSeconds) * time.Second,
		CountBackground: opts.Tracking.Background,
		CountIdle:       opts.Tracking.Idle,
		Presenter: discord.Presenter{
			Project:         strings.TrimSpace(opts.project),
			ShowName:        opts.Discord.ShowName,
			ShowProjectTime: opts.Discord.ShowTime,
			HideDimensions:  !opts.Discord.ShowDimensions,
			Logo:            opts.Discord.Logo,
			Workspace:       opts.Discord.Workspace,
		},
	}
	if opts.Discord.Enabled && !opts.preview {
		runner.Publish = func(a discord.Activity) (app.Presence, error) {
			pipe, err := discord.OpenPipe()
			if err != nil {
				return nil, err
			}
			return discord.Publish(pipe, opts.appID, a)
		}
	}
	if opts.Tracking.Enabled && !opts.preview {
		store, err := openHistory()
		if err != nil {
			logger.Warn("project tracking unavailable", "error", err)
		} else {
			defer store.Close()
			if opts.Tracking.Private {
				opts.identity.PrivateKey, err = historyKey(true)
				if err != nil {
					return fmt.Errorf("private history unavailable: %w", err)
				}
			}
			runner.OnPaintClosed = store.Close
			runner.Tracker = &tracker.Tracker{History: store, Identity: opts.identity, TrackUnsaved: opts.Tracking.Unsaved,
				CheckpointInterval: time.Duration(opts.Tracking.CheckpointSeconds) * time.Second}
		}
	}
	logger.Info("watching for Clip Studio Paint", "preview", opts.preview, "discord", runner.Publish != nil, "tracking", runner.Tracker != nil, "idle_threshold", opts.idleThreshold)
	runner.Run(ctx)
	return nil
}

func openHistory() (*storage.Store, error) {
	path, err := historyPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	return storage.ForWatcher(path)
}
