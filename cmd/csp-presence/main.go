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
	"strconv"
	"syscall"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/app"
	"github.com/Xeliia/csp-discord-presence/internal/discord"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
	"golang.org/x/sys/windows"
)

// Optionally set at build time with -ldflags "-X main.defaultAppID=...".
var defaultAppID string

func main() {
	appID := flag.String("discord-app-id", cmp.Or(os.Getenv("CSP_DISCORD_APP_ID"), defaultAppID), "Discord application ID (or set CSP_DISCORD_APP_ID)")
	duration := flag.Duration("duration", 0, "stop after a test interval, for example 16s (default waits for Ctrl+C)")
	flag.Parse()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger, *appID, *duration); err != nil {
		logger.Error("cannot start CSP Presence", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, appID string, duration time.Duration) error {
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
	if id, err := strconv.ParseUint(appID, 10, 64); err != nil || id == 0 {
		return fmt.Errorf("supply a numeric Discord application ID via -discord-app-id or CSP_DISCORD_APP_ID")
	}
	if duration < 0 {
		return fmt.Errorf("duration must be non-negative")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, duration)
		defer cancel()
	}
	runner := app.Runner{
		Log:          logger,
		PaintRunning: monitor.PaintRunning,
		Publish: func() (app.Presence, error) {
			pipe, err := discord.OpenPipe()
			if err != nil {
				return nil, err
			}
			return discord.Publish(pipe, appID, "In Clip Studio Paint", "")
		},
	}
	logger.Info("watching for Clip Studio Paint")
	runner.Run(ctx)
	return nil
}
