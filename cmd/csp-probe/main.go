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
)

func main() {
	interval := flag.Duration("interval", 2*time.Second, "polling interval for CSP/window/idle probe")
	once := flag.Bool("once", false, "print one snapshot and exit")
	appID := flag.String("discord-app-id", os.Getenv("CSP_DISCORD_APP_ID"), "optional Discord Application ID to test SET_ACTIVITY")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fmt.Println("=== CSP Presence — Phase 0 Feasibility Probe ===")

	cleanupDiscord, discordSummary, discordErr := testDiscordPresence(*appID)
	defer cleanupDiscord()
	if discordErr != nil {
		fmt.Printf("[Discord] %v\n", discordErr)
	} else {
		fmt.Printf("[Discord] %s\n", discordSummary)
	}

	printSnapshot()
	if *once {
		return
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
			printSnapshot()
		}
	}
}

func printSnapshot() {
	now := time.Now().Format("15:04:05")
	procs, err := listProcesses()
	if err != nil {
		fmt.Printf("[%s] error listing processes: %v\n", now, err)
		return
	}

	procByPID := make(map[uint32]string, len(procs))
	cspPIDs := make(map[uint32]string)
	for _, p := range procs {
		procByPID[p.PID] = p.ExeName
		if isCSPProcessName(p.ExeName) {
			cspPIDs[p.PID] = p.ExeName
		}
	}

	idleDur, idleErr := getSystemIdleDuration()
	idleText := "unknown"
	if idleErr == nil {
		idleText = fmt.Sprintf("%dms", idleDur.Milliseconds())
	}

	fgHWND, fgPID := getForegroundInfo()
	fgExe := procByPID[fgPID]
	if fgExe == "" {
		fgExe = fmt.Sprintf("pid:%d", fgPID)
	}
	_, fgIsCSP := cspPIDs[fgPID]

	fmt.Printf("\n[%s] idle=%s | fg=%s (pid=%d, isCSP=%v) | csp_procs=%d\n",
		now, idleText, fgExe, fgPID, fgIsCSP, len(cspPIDs))

	if len(cspPIDs) == 0 {
		fmt.Println("  CSP processes: (none running)")
		return
	}

	for pid, exe := range cspPIDs {
		fmt.Printf("  PROC pid=%d exe=%s\n", pid, exe)
	}

	wins, err := listVisibleWindows(cspPIDs, fgHWND)
	if err != nil {
		fmt.Printf("  error listing CSP windows: %v\n", err)
		return
	}
	if len(wins) == 0 {
		fmt.Println("  CSP visible windows: (none)")
		return
	}
	for _, w := range wins {
		focus := "BG"
		if w.Foreground {
			focus = "FG"
		}
		fmt.Printf("  WIN  [%s] pid=%d class=%q title=%q\n", focus, w.PID, w.ClassName, w.Title)
	}
}
