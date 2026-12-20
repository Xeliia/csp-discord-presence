//go:build windows

package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --manifest none --icon ../../assets/app_logo.png --out rsrc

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

	"github.com/Xeliia/csp-discord-presence/assets"
	"github.com/Xeliia/csp-discord-presence/internal/activity"
	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"github.com/Xeliia/csp-discord-presence/internal/preview"
	"github.com/Xeliia/csp-discord-presence/internal/settingsui"
	"github.com/Xeliia/csp-discord-presence/internal/storage"
	"github.com/Xeliia/csp-discord-presence/internal/tracker"
	"github.com/Xeliia/csp-discord-presence/internal/tray"
	"golang.org/x/sys/windows"
)

// Optionally set at build time with -ldflags "-X main.defaultAppID=... -X main.defaultLogo=...".
var (
	appVersion   = "v0.9.2"
	defaultAppID string
	defaultLogo  string
)

func main() {
	// The release uses the GUI subsystem. Reuse the calling terminal for
	// command output without opening a window on an ordinary desktop launch.
	if len(os.Args) > 1 {
		attachParentConsole()
	}
	opts, err := parseOptions(os.Args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		if opts.preview || !opts.General.Tray && opts.startup == "" && !opts.check && !opts.checkDiscord && opts.history == "" {
			ensureConsole()
		}
		switch {
		case opts.startup != "":
			err = manageStartup(opts)
		case opts.check:
			fmt.Println("Configuration valid. Watcher not started.")
		case opts.checkDiscord:
			target := discord.Target{AppID: opts.appID, Username: opts.Discord.Username}
			err = target.Check()
			if err == nil {
				fmt.Println("Discord desktop connection verified. No activity sent. Profile visibility depends on Discord sharing settings.")
			}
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
		reportError(err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, opts options) error {
	return runSingleton(logger, opts, `Local\CSPPresenceSingleton`)
}

func runSingleton(logger *slog.Logger, opts options, mutexName string) error {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return err
	}
	mutex, err := windows.CreateMutex(nil, false, name)
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if err == windows.ERROR_ALREADY_EXISTS {
		if opts.history != "" {
			return errors.New("exit the watcher from the tray or with Ctrl+C before managing history")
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
	var title *document.TitleReader
	if opts.General.TitleOCR {
		logger.Info("local Paint title bar OCR enabled")
		title = new(document.TitleReader)
		detector.ReadTitle = title.Read
		defer document.CloseOCRWorker()
	}
	sampler := app.Sampler{
		Windows:   func() (monitor.Snapshot, error) { return monitor.PaintWindows(opts.Process.Names) },
		Idle:      activity.IdleDuration,
		Documents: document.Resolver{Detector: detector, PollInterval: time.Duration(opts.Activity.PollSeconds) * time.Second},
	}
	path, _ := historyPath()
	setup := tray.WorkSetup{TitleOCR: title != nil, Share: opts.Discord.ShowTime && opts.Discord.Enabled}
	var previewStore *preview.Store
	var regionStore *preview.RegionStore
	if path != "" {
		appDir := filepath.Dir(path)
		setup.Reader = document.OpenWorkReader(filepath.Join(appDir, "work-time.json"))
		sampler.WorkTime = func(w monitor.Window) document.WorkTime {
			return setup.Reader.Read(w, title)
		}
		previewStore = preview.OpenStore(appDir)
		regionStore = preview.OpenRegionStore(appDir)
		cleanCtx, cancelClean := context.WithTimeout(ctx, 5*time.Second)
		if err := previewStore.CleanupPending(cleanCtx); err != nil {
			logger.Warn("could not clean up leftover preview object", "error", err)
		}
		cancelClean()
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
		OnPaintClosed: func() error {
			document.CloseOCRWorker()
			return nil
		},
		Presenter: discord.Presenter{
			Project:              strings.TrimSpace(opts.project),
			ShowName:             opts.Discord.ShowName,
			ShowProjectTime:      opts.Discord.ShowTime,
			HideDimensions:       !opts.Discord.ShowDimensions,
			ShowDockedDimensions: opts.Discord.ShowDockedDimensions,
			Logo:                 opts.Discord.Logo,
			Workspace:            opts.Discord.Workspace,
		},
	}
	var previewMgr *preview.Manager
	if opts.Discord.Enabled && !opts.preview {
		target := discord.Target{AppID: opts.appID, Username: opts.Discord.Username}
		runner.Publish = func(a discord.Activity) (app.Presence, error) {
			return target.Publish(a)
		}
		if previewStore != nil {
			previewMgr = &preview.Manager{
				Store: previewStore,
				Log:   logger,
			}
			runner.CanvasPreview = previewMgr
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
			runner.OnPaintClosed = func() error {
				document.CloseOCRWorker()
				return store.Close()
			}
			runner.Tracker = &tracker.Tracker{History: store, Identity: opts.identity, TrackUnsaved: opts.Tracking.Unsaved,
				CheckpointInterval: time.Duration(opts.Tracking.CheckpointSeconds) * time.Second}
		}
	}
	if opts.General.Tray && !opts.preview {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		controls := app.NewControls(opts.Discord.Enabled, opts.Tracking.Enabled)
		controls.SetPreviewConfigured(previewStore.Configured())
		settingsSrv := settingsui.New(settingsui.Deps{
			ConfigPath:     opts.path,
			HistoryPath:    path,
			Version:        appVersion,
			Controls:       controls,
			PreviewStore:   previewStore,
			RegionStore:    regionStore,
			PreviewManager: previewMgr,
			LogoPNG:        assets.LogoPNG,
			AppLogoPNG:     assets.AppLogoPNG,
			CaptureWindow: func() ([]byte, int, int, error) {
				return preview.CapturePaintWindowSnapshot(opts.Process.Names)
			},
			CaptureForUpload: func() ([]byte, error) {
				return preview.CaptureActiveCanvas(opts.Process.Names, regionStore)
			},
		})
		defer settingsSrv.Close()
		// A missing path also prevents openHistory from making a tracker.
		icon, err := tray.Start(controls, path, cancel, setup, tray.PreviewSetup{
			Store:        previewStore,
			Region:       regionStore,
			Manager:      previewMgr,
			ProcessNames: opts.Process.Names,
			OpenSettings: settingsSrv.Open,
		})
		if err != nil {
			return fmt.Errorf("could not create the tray icon: %w. Try -tray=false for console mode", err)
		} else {
			defer icon.Close()
			runner.Controls = controls
			runner.WhilePaused = func() (bool, error) {
				sampler.Documents.Resolve(monitor.Snapshot{})
				return monitor.PaintRunning(opts.Process.Names)
			}
			tray.DetachOwnedConsole()
		}
	}
	logger.Info("watching for Clip Studio Paint", "preview", opts.preview, "discord", runner.Publish != nil, "tracking", runner.Tracker != nil, "idle_threshold", opts.idleThreshold, "tray", runner.Controls != nil)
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
