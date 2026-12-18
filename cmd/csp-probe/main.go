//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Xeliia/csp-discord-presence/internal/activity"
	"github.com/Xeliia/csp-discord-presence/internal/document"
	"github.com/Xeliia/csp-discord-presence/internal/monitor"
)

func main() {
	interval := flag.Duration("interval", 2*time.Second, "polling interval for CSP/window/idle probe")
	duration := flag.Duration("duration", 0, "stop sampling after this duration (0 waits for Ctrl+C)")
	once := flag.Bool("once", false, "print one snapshot and exit")
	children := flag.Bool("children", false, "include visible Paint child window classes and captions")
	ocr := flag.Bool("title-ocr", false, "use local Windows OCR on the focused Paint title bar and print its text")
	appID := flag.String("discord-app-id", os.Getenv("CSP_DISCORD_APP_ID"), "optional Discord Application ID to test SET_ACTIVITY")
	testPreview := flag.Bool("test-preview", false, "run synthetic-image Supabase Storage + Discord URL probe and exit")
	envPath := flag.String("env", ".env", "path to .env file for -test-preview")
	flag.Parse()
	if *interval <= 0 || *duration < 0 {
		fmt.Fprintln(os.Stderr, "interval must be positive and duration must be non-negative")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *testPreview {
		hold := *duration
		if hold == 0 {
			hold = 20 * time.Second
		}
		if err := runPreviewProbe(ctx, *envPath, *appID, hold); err != nil {
			fmt.Fprintf(os.Stderr, "preview probe error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	fmt.Println("=== CSP Presence — Phase 0 Feasibility Probe ===")

	cleanupDiscord, discordErr := testDiscordPresence(*appID)
	if discordErr != nil {
		fmt.Printf("[Discord] %v\n", discordErr)
	} else if cleanupDiscord != nil {
		defer cleanupDiscord()
	}

	detector := document.WindowDetector{}
	if *ocr {
		reader := new(document.TitleReader)
		detector.ReadTitle = func(w monitor.Window) string {
			title := reader.Read(w)
			fmt.Printf("  OCR title=%q\n", title)
			return title
		}
	}
	printSnapshot(*children, detector)
	if *once {
		return
	}
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}

	fmt.Printf("\nPolling every %s (press Ctrl+C to stop)...\n", *interval)
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("\nStopping probe...")
			return
		case <-ticker.C:
			printSnapshot(*children, detector)
		}
	}
}

func printSnapshot(children bool, detector document.Detector) {
	now := time.Now().Format("15:04:05.000")
	cspPIDs, err := monitor.CSPProcesses()
	if err != nil {
		fmt.Printf("[%s] error listing processes: %v\n", now, err)
		return
	}

	idleDur, idleErr := activity.IdleDuration()
	idleText := "unknown"
	if idleErr == nil {
		idleText = fmt.Sprintf("%dms", idleDur.Milliseconds())
	}

	fgHWND, fgPID := monitor.ForegroundInfo()
	fgRole := monitor.ProcessRole(cspPIDs[fgPID])
	if fgHWND == 0 || fgPID == 0 {
		fgRole = "unknown"
	} else if fgRole == "" {
		fgRole = "other"
	}

	fmt.Printf("\n[%s] idle=%s | fg=%s | csp_procs=%d\n", now, idleText, fgRole, len(cspPIDs))

	if len(cspPIDs) == 0 {
		fmt.Println("  CSP processes: (none running)")
		return
	}

	for pid, exe := range cspPIDs {
		fmt.Printf("  PROC pid=%d role=%s exe=%s\n", pid, monitor.ProcessRole(exe), exe)
	}

	wins, err := monitor.VisibleWindows(cspPIDs, fgHWND, children)
	if err != nil {
		fmt.Printf("  error listing CSP windows: %v\n", err)
		return
	}
	if len(wins) == 0 {
		fmt.Println("  CSP visible windows: (none)")
		return
	}
	if doc := detector.Detect(wins); doc.Source != "" {
		fmt.Printf("  DOCUMENT source=%s workspace=%t name=%q", doc.Source, doc.Workspace, doc.Name)
		if doc.Width > 0 {
			fmt.Printf(" pixels=%dx%d", doc.Width, doc.Height)
		}
		fmt.Println()
	}
	for _, w := range wins {
		if w.Parent != 0 {
			fmt.Printf("  CHILD root=%#x class=%q title=%q\n", w.Parent, w.ClassName, w.Title)
			continue
		}
		focus := "BG"
		if w.Foreground {
			focus = "FG"
		}
		fmt.Printf("  WIN  [%s] hwnd=%#x pid=%d minimized=%v class=%q title=%q\n", focus, w.HWND, w.PID, w.Minimized, w.ClassName, w.Title)
	}
}
