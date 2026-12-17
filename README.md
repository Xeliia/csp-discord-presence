# CSP Presence

A small Windows companion for Clip Studio Paint. It sets Discord Rich Presence while Paint runs, clears it when Paint closes, and watches for the next launch. It reconnects if Discord restarts.

The default activity is **In Clip Studio Paint**. A focused floating canvas can show **Canvas open** and its pixel dimensions. Document names and local title-bar recognition are both off by default. Active drawing time, idle states, TOML settings and automatic startup are planned.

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
- Updates use the latest observation at approximately 15-second intervals. Uncertain readings fall back to the alias or generic activity. Closing Paint clears the activity on the next process check.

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

The diagnostic probe prints window captions and optional OCR text that can contain private names. Review logs before sharing them. See the [project docs](.docs/README.md) and [Phase 2 verification guide](.docs/phase-2-documents.md).
