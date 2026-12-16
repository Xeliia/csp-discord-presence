package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("csp-presence initialized", "status", "scaffold")
	logger.Info("waiting for implementation (see .docs/README.md for Phase 0 next steps)")

	<-ctx.Done()
	logger.Info("shutting down gracefully")
}
