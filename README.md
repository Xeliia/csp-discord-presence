# CSP Presence

A small Windows companion for Clip Studio Paint. It sets Discord Rich Presence while Paint runs, clears it when Paint closes, and watches for the next launch. It reconnects if Discord restarts.

The watcher uses Paint focus and recent Windows input to distinguish drawing, idle time and reference breaks. It never reads keystrokes or brush strokes. It saves recognized project names and drawing time locally by default. Sharing names or totals on Discord and reading docked title bars are separate opt-ins.

## Quick start on Windows

1. Extract the configured Windows x64 release ZIP to a permanent folder.
2. Sign in to Discord desktop and double-click **csp-presence.exe**. Leave the console open or enable the [optional tray controls](#windows-tray-controls-preview).
3. Open Clip Studio Paint. The watcher also detects Paint if it was already open. Stop with **Ctrl+C** or **Exit CSP Presence** in the tray.

**No Developer Portal setup is needed for the configured release.** The publisher supplies a shared application ID when building it. The watcher uses your local Discord client. The executable icon comes from the included [logo](assets/csp_logo.png). Discord profile images are configured separately.

For a local test without publishing or saving history, open PowerShell in the extracted folder and run `.\csp-presence.exe -preview -duration 15s`. The desktop client and a registered application are needed for [Rich Presence over RPC](https://docs.discord.com/developers/discord-social-sdk/development-guides/setting-rich-presence#rich-presence-without-authentication).

### Optional settings

Copy `config.example.toml` to `%APPDATA%\CSPPresence\config.toml` if you want to customize the watcher. These commands preserve an existing file.

```powershell
$folder = Join-Path $env:APPDATA 'CSPPresence'
New-Item -ItemType Directory -Force -Path $folder | Out-Null
$file = Join-Path $folder 'config.toml'
if (!(Test-Path -LiteralPath $file)) { Copy-Item .\config.example.toml $file }
notepad.exe $file
```

Leave `application_id = ""` to use the included ID. Set `enabled = false` under `[discord]` for local history alone. On Paint 4.0.3, docked tabs often need `title_ocr = true` under `[general]` for drawing detection. Run `.\csp-presence.exe -check-config` and restart after editing.

## Build from source

Source builds and packages made with `-Unconfigured` need an application ID for Discord. Use Windows 10/11 and Go 1.26 or newer to build from source. In the [Discord Developer Portal](https://discord.com/developers/applications), create or select an application named **Clip Studio Paint** and copy its Application ID. No public key, bot token or asset upload is needed for this text-only activity.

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

The ID lookup order is the flag, `CSP_DISCORD_APP_ID`, the TOML file, then a built-in ID. Building with a default ID embeds it in the executable. The repository does not include a default ID.

## Choose how it runs

The examples below use the source build in `bin`. For the portable package, run `.\csp-presence.exe` instead.

- **Resident** is the default. When Paint closes, presence clears and the watcher waits for the next launch.
- **One Paint session** uses `-exit-on-close` or `general.exit_when_csp_closes = true`. It waits until Paint has been detected and exits on its next confirmed closure.
- **Local history only** uses `-discord=false`. This needs no application ID and still records eligible time.
- **Windows sign-in** is optional. Set `start_with_windows = true` in the file, save it, then run the following from the permanent installation. Ordinary launches never edit the registry.

```powershell
.\bin\csp-presence.exe -startup apply
.\bin\csp-presence.exe -startup status
```

This registers the executable and absolute config path for your Windows user under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` as `CSPPresence`. Use the file for persistent options, including tray mode and any application ID override. Temporary command-line flags are not copied. To turn it off, use `-startup remove` or set the option to false and apply again. Remove the entry before moving the executable.

### Windows tray controls (preview)

Run `.\csp-presence.exe -tray` from the extracted folder, or set `tray = true` under `[general]` for double-click and sign-in launches. Click the logo near the clock, or look under **Show hidden icons**. The menu shows the current state and today's tracked time, project count and session count without document names. Reopen it to refresh.

| Control | Effect |
|---|---|
| **Hide Discord activity** | Clears this app's activity while local tracking continues. Uncheck to show activity with a fresh timer. If you share project totals, those still include tracked time while hidden. |
| **Pause watcher** | Clears activity and stops counting. Only process checks continue for Paint detection. **Resume watcher** keeps your Hide setting. |
| **Exit CSP Presence** | Finishes the session, clears activity and removes the icon. |

Hide and Pause reset when you restart the watcher. Use `[discord]` → `enabled = false` to keep publishing off across launches. For private local records, see [private history](#keep-names-out-of-new-history). If the menu says **Discord clear unconfirmed**, check Discord before assuming the status disappeared.

Tray mode closes a console it owns after Windows accepts the icon. A terminal you launched it from stays open. If registration fails, the watcher stays in console mode. Use `-tray=false` to see logs. The local `-preview` command always stays in the console.

### Configuration

The [commented example](config.example.toml) lists every setting. The watcher uses defaults if its normal file is missing. To select another file, pass `-config "C:\path\config.toml"`. A requested file must exist. Restart after editing. Explicit command-line options, including `-show-document-name=false`, override TOML values.

| Section | What you can change |
|---|---|
| general | Startup preference, tray mode, exit on close, title OCR and log level (debug, info, warn or error) |
| process | Paint executable names, matched exactly without regard to case. Use only Paint processes you trust. The Clip Studio hub is excluded. |
| discord | Enable publishing, set the application ID, choose name, dimensions and total visibility, and supply optional image keys |
| activity | Idle threshold in minutes (1–1440), active poll seconds (1–60) and dormant poll seconds (1–300) |
| tracking | Private history, project mappings, default names, background and idle counting, checkpoint seconds (1–3600) |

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

The watcher opens SQLite on the first tracked canvas or when recovering an interrupted write. It closes the connection when Paint exits. It saves active time across launches in `%LOCALAPPDATA%\CSPPresence\history.db`. This local SQLite file contains display names, session times and verified dimensions when available. It contains no artwork. Tracking continues if Discord disconnects.

```powershell
# Show the project's cumulative time on Discord while drawing, keeping its name private
.\bin\csp-presence.exe -title-ocr -show-project-time

# Run without opening or writing local history
.\bin\csp-presence.exe -title-ocr -tracking=false
```

- By default only consecutive Drawing readings count. A gap over three monitor intervals starts a new session. A crash can lose about one checkpoint interval of progress. Optional background or idle counting includes time away from drawing and can overstate active work.
- Paint provides a display name without a reliable path. By default, files with the same name share a total, even in different folders. A rename or OCR error can split the history. A public alias does not change which project gets credit.
- Names like `Illustration1`, `Canvas` and `Untitled` are skipped unless you add `-track-unsaved`. Paint's edit marker cannot reliably identify unsaved canvases. A custom name can be tracked even before the first save.

### Keep names out of new history

Run `.\bin\csp-presence.exe -private-history` or set `private_history = true` under `[tracking]`. The watcher uses local pseudonyms, omits stored dimensions and suppresses detected Discord names even if name sharing was enabled. A manual `-project` label is still public. Discord dimensions and cumulative time have their own settings. Dates and durations remain readable.

Private mode starts separate totals and leaves earlier records in place. Keep `%LOCALAPPDATA%\CSPPresence\history.key` safe. Losing this file breaks the connection to earlier private totals. Keep it separate from database copies you share. Anyone with both may be able to guess canvas names.

### Keep totals across renames

For one run, use `-local-project "Sketch=poster-01"` to assign the display name Sketch to a local project. This keeps the ID off Discord. For continuing work after Save As, add these settings under the existing `[tracking]` section.

```toml
project_ids = { "Sketch" = "poster-01", "Final Poster" = "poster-01" }
default_name_patterns = ["イラスト*", "Sin título*"]
```

- Mappings match exact display names ignoring case. IDs accept 1–64 letters A–Z, digits, underscores and hyphens. The command-line mapping overrides the matching config entry. These names remain readable in your config or shell history.
- If two drawings both appear as Sketch, use a different ID on separate runs. The watcher cannot distinguish identical docked names on the same window automatically.
- Explicit mappings take priority over the default-name filter. Additional patterns accept wildcards such as `*` and `?`. With `-track-unsaved`, each observed visit to a default-named canvas gets a temporary ID. Leaving the canvas or losing recognition can start another visit. Move selected sessions to a permanent ID if needed.

### Correct or delete recorded sessions

Stop the watcher with Ctrl+C or **Exit CSP Presence** first. These commands are local and work without Discord. Run the list command privately because it shows saved names. Add `-private-history` to hide labels.

```powershell
.\bin\csp-presence.exe -history list

# Preview assigning two sessions to the same local project
.\bin\csp-presence.exe -history move -sessions 12,15 -to poster-01

# Preview deleting just one session
.\bin\csp-presence.exe -history delete -sessions 12
```

Replace the example numbers with **session IDs**. Check the dates and durations. A move or delete only takes effect when repeated with the exact `-confirm` code printed by the preview. Changes are permanent. Back up the closed database first. A move changes selected past sessions. Set a matching project mapping for future work. Deletion removes the selected records from the app and does not erase backups or guarantee physical erasure.

## Choose what to share

Choose one command. Stop a running watcher with Ctrl+C or **Exit CSP Presence** before changing options.

```powershell
# Detect docked tabs and an empty workspace, keeping document names private
.\bin\csp-presence.exe -title-ocr

# Also share recognized canvas names publicly
.\bin\csp-presence.exe -title-ocr -show-document-name

# Show a public alias instead of a detected name
.\bin\csp-presence.exe -title-ocr -project "Sketchbook"
```

- **Floating canvas** means a separate movable window. The companion checks the focused Paint window's caption. It removes paths, zoom, resolution and the unsaved edit marker before displaying a name.
- **Docked tabs** share the main window. On the tested Paint 4.0.3 installation, its native caption stayed generic. The optional `-title-ocr` mode uses Windows PowerShell and local Windows OCR to read a narrow, verified title strip in memory. It requires a visible title bar and Paint in front. It does not save or upload images. New OCR names require two matching foreground polls. A docked name expires after 30 seconds without foreground confirmation. OCR can still misread names.
- **Manual label** overrides detected names, including when recognition is unavailable or another app has focus. A recognized empty workspace still shows **No active canvas**. A label is public for the duration of the run.
- The watcher logs local changes at the next poll, usually within two seconds. Discord updates are spaced at least 15 seconds apart on an existing connection, so brief transitions can be skipped. Closing Paint clears the activity on the next process check.

### Optional Discord images

The publisher or the owner of a custom Discord application can upload the [logo](assets/csp_logo.png) and optionally the [workspace image](assets/csp_workspace.jpg) to the application's Rich Presence art assets in the Developer Portal. Copy their exact keys into `csp_logo_asset_key` and `csp_workspace_asset_key` under `[discord]`. The workspace uses the logo if its own key is empty. Leave both blank for text only. The companion sends keys to Discord and never uploads files.

## Troubleshooting and removal

See [known issues and workarounds](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/known-issues.md) for detection limits, performance measurements and proposed fixes.

- **No activity** — Check `-check-config`, the application ID, Discord desktop and activity sharing. Run Paint itself. A second watcher exits if one is already running.
- **Only generic activity** — Try `-preview -title-ocr` with a visible Paint title bar. A blocked or ambiguous reading leaves presence generic. An alias can supply a public label.
- **History unavailable** — Brief locks and full-disk errors retry automatically. Time during the pause is excluded. For persistent failures, check that your account can write to `%LOCALAPPDATA%\CSPPresence`, then restart. Avoid editing SQLite files while the watcher runs.
- **Uninstall** — Run `.\bin\csp-presence.exe -startup remove` from the registered location, stop the watcher with Ctrl+C or **Exit CSP Presence** and remove the application folder. Keep or delete your config and local history separately. Deleting `history.db` and its companion files permanently discards saved time.

## Development

```powershell
go test ./...
go vet ./...

# Rebuild the checked-in x64 icon resource after changing assets/csp_logo.png
go generate ./cmd/csp-presence

# Build a configured ZIP in dist using the project's PUBLIC numeric application ID
.\scripts\build-release.ps1 -ApplicationId "<APPLICATION_ID>"

# Or build a package for users who supply their own ID
.\scripts\build-release.ps1 -Unconfigured

# With no watcher running, sample the portable build in isolation
.\scripts\measure-idle.ps1
.\scripts\measure-idle.ps1 -Tray

# Inspect local window captions without publishing a Discord activity
go run ./cmd/csp-probe -once -discord-app-id=

# Inspect docked-tab recognition locally, then switch to Paint
go run ./cmd/csp-probe -title-ocr -duration 30s -discord-app-id=
```

The release script writes a SHA-256 checksum next to the ZIP. Compare it with `Get-FileHash -Algorithm SHA256 .\dist\csp-presence-windows-amd64.zip`. It also accepts the public ID through `CSP_RELEASE_APP_ID`. Anyone with the executable can read it. Never pass a bot token, client secret or account credentials. The build and measurement commands do not publish a Discord status.

The diagnostic probe prints window captions and optional OCR text that can contain private names. The watcher's `-preview` mode prints state changes without document names. See the [project docs](https://github.com/Xeliia/csp-discord-presence/tree/main/.docs) and [Phase 5 verification log](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/phase-5-release.md).
