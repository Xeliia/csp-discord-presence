# CSP Presence

A small Windows companion for Clip Studio Paint. It sets Discord Rich Presence while Paint runs, clears it when Paint closes, and watches for the next launch. It reconnects if Discord restarts.

The watcher uses Paint focus and recent Windows input to distinguish drawing, idle time and reference breaks. It never reads keystrokes or brush strokes. It saves recognized project names and drawing time locally by default. Sharing names or totals on Discord and reading docked title bars are separate opt-ins.

## Run on Windows

Use Windows 10/11, Discord desktop and Go 1.26 or newer to build from source. In the [Discord Developer Portal](https://discord.com/developers/applications), create or select an application named **Clip Studio Paint** and copy its Application ID. No public key, bot token or asset upload is needed for this text-only activity.

From PowerShell in the repository root, replace the placeholder with the numeric ID.

```powershell
$env:CSP_DISCORD_APP_ID = "<APPLICATION_ID>"
go build -o bin/csp-presence.exe ./cmd/csp-presence
.\bin\csp-presence.exe
```

Leave the console running. Start Paint itself, since the Clip Studio hub alone does not trigger presence. Stop the companion with **Ctrl+C** to clear the activity. A second launch exits without changing the first instance.

- To try it briefly, run `.\bin\csp-presence.exe -duration 16s` with Paint already open.
- To override the ID for one run, use `-discord-app-id "<APPLICATION_ID>"`.
- To make a local executable that also works by double-clicking, build with the environment variable above set.

```powershell
go build -ldflags "-X main.defaultAppID=$env:CSP_DISCORD_APP_ID" -o bin/csp-presence.exe ./cmd/csp-presence
```

The flag takes priority over the environment variable, then the built-in ID. Building with a default ID embeds it in the executable. The repository does not include a default ID.

## Preview activity locally

This command needs no application ID, makes no Discord connection and never opens the history database. Stop any existing watcher first. With Paint in front, open a canvas, leave the pen and mouse untouched for 12 seconds, then switch to a reference app and return.

```powershell
.\bin\csp-presence.exe -preview -title-ocr -idle-threshold 8s -duration 90s
```

| Local state | When it applies | Default Discord display |
|---|---|---|
| Drawing | Recognized canvas in focus with recent input | Currently Drawing, with a session timer and verified dimensions when available |
| Idle | Same canvas in focus without input for five minutes by default | Idle / AFK, no timer |
| Background | Another app is in front and an open canvas is known | Canvas open, no timer |
| CSPWorkspace | Paint's empty workspace is recognized | Browsing Clip Studio · No active canvas |
| CSPClosed | Paint exits | Activity cleared |

`Unconfirmed` means the watcher lacks reliable information. It falls back to **In Clip Studio Paint** or your public alias. For docked canvases, use `-title-ocr` to enable recognition. Without it, the main window on Paint 4.0.3 reports the same caption with and without a canvas.

The timer measures the current uninterrupted drawing period. It restarts when you return from idle or background, switch documents or regain a confirmed reading. Use `-idle-threshold 10m` to change the default.

## Track drawing time

The watcher saves active time across launches in `%LOCALAPPDATA%\CSPPresence\history.db`. This local SQLite file contains display names, session times and verified dimensions when available. It contains no artwork. Tracking continues if Discord disconnects.

```powershell
# Show the project's cumulative time on Discord while drawing, keeping its name private
.\bin\csp-presence.exe -title-ocr -show-project-time

# Run without opening or writing local history
.\bin\csp-presence.exe -title-ocr -tracking=false
```

- Only consecutive Drawing readings count. A long polling gap, such as sleep, starts a new session. A crash can lose roughly the last minute of progress.
- Paint provides a display name without a reliable path. Files with the same name share a total, even in different folders. A rename or OCR error can split the history. A public alias does not change which project gets credit.
- Names like `Illustration1`, `Canvas` and `Untitled` are skipped unless you add `-track-unsaved`. Paint's edit marker cannot reliably identify unsaved canvases. A custom name can be tracked even before the first save.
- Command-line flags control this build. TOML loading and automatic startup are planned for Phase 5. See the [Phase 4 verification log](.docs/phase-4-tracking.md) for recovery details and checks.

## Choose what to share

Choose one command. Stop a running watcher with Ctrl+C before changing options.

```powershell
# Detect docked tabs and an empty workspace, keeping document names private
.\bin\csp-presence.exe -title-ocr

# Also share recognized canvas names publicly
.\bin\csp-presence.exe -title-ocr -show-document-name

# Show a public alias instead of a detected name
.\bin\csp-presence.exe -title-ocr -project "Sketchbook"
```

- **Floating canvas** means a separate movable window. The companion checks the focused Paint window's caption. It removes paths, zoom, resolution and the unsaved edit marker before displaying a name.
- **Docked tabs** share the main window. On the tested Paint 4.0.3 installation, its native caption stayed generic. The optional `-title-ocr` mode uses Windows PowerShell and local Windows OCR to read a narrow, verified title strip in memory. It requires a visible title bar and Paint in front. It does not save or upload images. OCR can misread names, so try the local probe before sharing them.
- **Manual label** overrides detected names, including when recognition is unavailable or another app has focus. A recognized empty workspace still shows **No active canvas**. A label is public for the duration of the run.
- The watcher logs local changes at the next poll, usually within two seconds. Discord updates are spaced at least 15 seconds apart on an existing connection, so brief transitions can be skipped. Closing Paint clears the activity on the next process check.

The [logo](assets/csp_logo.png) and [workspace image](assets/csp_workspace.jpg) are reference assets. The current activity is text-only.

## Development

```powershell
go test ./...
go vet ./...

# Inspect local window captions without publishing a Discord activity
go run ./cmd/csp-probe -once -discord-app-id=

# Inspect docked-tab recognition locally, then switch to Paint
go run ./cmd/csp-probe -title-ocr -duration 30s -discord-app-id=
```

The diagnostic probe prints window captions and optional OCR text that can contain private names. The watcher's `-preview` mode prints state changes without document names. See the [project docs](.docs/README.md), [document detection guide](.docs/phase-2-documents.md) and [Phase 3 verification log](.docs/phase-3-activity.md).
