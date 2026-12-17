<p align="center">
  <img src="assets/csp_logo.png" width="88" height="88" alt="">
</p>

# CSP Presence

CSP Presence is a Windows companion for **Clip Studio Paint**. It shows what you're doing on Discord and keeps track of how much time you spend on each drawing. You can use either feature on its own.

Start it once and leave it running. It detects Paint even if you opened Paint first. When you close Paint, CSP Presence finishes the drawing session and waits for your next one. You can also [start it automatically with Windows](#start-with-windows).

**[Download v0.1.1 for Windows x64](https://github.com/Xeliia/csp-discord-presence/releases/tag/v0.1.1)** · Prerelease · [Tested setup and limitations](#tested-setup-and-limitations)

[Features](#features) · [Quick start](#quick-start) · [Discord status](#what-friends-see-on-discord) · [System tray](#run-in-the-system-tray) · [Settings](#save-your-settings) · [Privacy](#privacy-and-sharing) · [History](#drawing-history) · [Troubleshooting](#troubleshooting) · [Build from source](#build-from-source)

## Features

- **Automatic Discord Rich Presence.** Show when you're drawing, taking a break or looking at references in another app. CSP Presence reconnects if Discord restarts.
- **Session and project time.** See how long you've been drawing this session and how much time you've recorded on the same project across days. Project totals require a recognized, eligible canvas name.
- **Windows tray controls (preview).** Check today's time, projects and sessions. Hide your Discord activity, pause tracking or quit from the icon near the clock.
- **Control over what you share.** Keep document names private, use a public label like *Sketchbook*, or share a recognized name and project total.
- **Local drawing history.** Review sessions, correct project assignments and delete selected entries. You can keep recording time while Discord is closed.

## Tested setup and limitations

I’ve only been able to test CSP Presence on my own setup. I use **Clip Studio Paint PRO 4.0.3** on Windows x64 with a **Gaomon tablet running in Wintab mode**.

- **Other Paint versions and editions**, including EX and DEBUT, are untested. Window titles can differ, which may affect canvas recognition and time tracking.
- **Other tablets, drivers and Windows Ink** are untested. The Windows idle timer reset during a short pen-only check. Longer drawing sessions and the full five-minute idle threshold still need verification.
- **Docked tabs** showed a generic window title on the tested setup. If Discord only shows **In Clip Studio Paint**, try [local title recognition or a floating canvas](#detect-docked-tabs).

If you use a different setup, [try the local preview](#try-it-without-sharing-or-saving) before relying on the totals. See [known issues](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/known-issues.md) for other checks still in progress.

## Quick start

You'll need **Windows 10 or 11 (x64)** and **Clip Studio Paint**. For Discord activity, sign in to the **Discord desktop app** and enable activity sharing.

**Default privacy settings.** Discord can show your activity, session timer and verified canvas dimensions. CSP Presence saves recognized project names and cumulative totals locally. To change what gets shared or saved, see [Privacy and sharing](#privacy-and-sharing).

1. **Get the app.** Under **Assets** on the [v0.1.1 release page](https://github.com/Xeliia/csp-discord-presence/releases/tag/v0.1.1), download `csp-presence-windows-amd64.zip`. Choose **Extract All** and keep the folder somewhere permanent. GitHub's **Source code** archives require [building from source](#build-from-source).
2. **Launch `csp-presence.exe`.** Double-click it and find the [tray icon](#run-in-the-system-tray) near the clock, under **Show hidden icons** if needed. Upgrading from v0.1? Quit the old copy first. If you copied its settings, change `tray = false` to `tray = true` under `[general]`.
3. **Open Paint and a canvas.** Look for **Currently Drawing** on your Discord profile. If you see **In Clip Studio Paint**, the app found Paint but couldn't confirm the canvas. [Enable docked tab detection](#detect-docked-tabs) or use a floating canvas.
4. **Finish drawing.** Close Paint and close or minimize Clip Studio Start to clear your activity. To quit the companion too, choose **Exit CSP Presence** in the tray.

**The configured ZIP works without Discord Developer Portal setup.** It includes the publisher's application ID. Leave `application_id = ""` as it is. A plain source build or unconfigured package needs a separate ID to publish activity.

### Try it without sharing or saving

To run commands for the portable app, open the folder containing `csp-presence.exe` in File Explorer, type `powershell` in the address bar and press **Enter**. Stop any running copy before trying another mode. A second launch leaves the first copy unchanged.

```powershell
.\csp-presence.exe -preview -duration 60s | Out-Host
```

Switch to Paint and open a canvas. The console prints state changes for one minute, without document names, a Discord connection or history writes. Preview works without an application ID.

## What friends see on Discord

The table describes the current source build. The v0.1.1 download starts showing activity only when Paint runs and uses earlier wording for background and idle.

| What you're doing | Default Discord activity | Counts toward project time by default? |
|---|---|---|
| Using Clip Studio Start | **In Main Menu** · Picking or creating a canvas | No |
| Working on a recognized canvas | **Currently Drawing** with a timer and verified dimensions when available | Yes, for eligible projects |
| Switching to a reference app with a known canvas open | **Canvas open** · In background | No |
| Leaving a focused canvas idle for five minutes | **Canvas open** · Idle / AFK | No |
| Browsing a recognized empty workspace | **Browsing Clip Studio** · No active canvas | No |
| Running Paint without a confirmed canvas or workspace | **In Clip Studio Paint** | No |
| Closing Paint with Start closed or minimized | Activity clears | No |

For example, draw for 20 minutes, look at references for 5 minutes, then draw for another 10 minutes. The current session timer shows about **10 minutes**. The project gains about **30 minutes** of drawing time.

When Paint is closed, a visible Clip Studio Start window shows the menu card. With both open, Start takes over only when you bring it to the front. No launcher thumbnails or recent project names are read.

To check **Currently Drawing**, keep Paint in front and view your profile from another device. Switching to Discord on the same PC puts Paint in the background. With name sharing enabled, the first line can read **Drawing: Study** while working or **Canvas: Study** while idle or in the background.

CSP Presence estimates drawing from window focus and recent Windows input. It never records keystrokes, pen strokes or artwork. It checks about every two seconds while Paint is open. Updates on an existing Discord connection are spaced at least 15 seconds apart, so brief changes may stay local.

### Detect docked tabs

A **docked** canvas shares the main Paint window with other tabs. Some versions, including the tested Paint 4.0.3, give Windows the same title whether or not a canvas is open. This can produce `Unconfirmed` in preview.

- **Use a floating canvas.** Drag the canvas tab away from the tab row until it opens in its own window. CSP Presence can read a recognized window title directly.
- **Keep tabs docked.** Opt in to local title recognition with the command below. Bring Paint to the front and keep its title bar visible for two matching readings.

```powershell
.\csp-presence.exe -preview -title-ocr -idle-threshold 8s -duration 90s | Out-Host
```

If preview shows `Drawing`, stop it with **Ctrl+C**. Run `.\csp-presence.exe -title-ocr` for normal operation or [save the setting](#save-your-settings) for future launches.

This option uses Windows PowerShell and Windows text recognition (OCR) on a narrow, verified title strip in memory. It never saves or uploads the image. OCR can misread a name. Keep name sharing off for sensitive projects. A docked title expires after 30 seconds away from Paint. By default, only native window titles supply public dimensions.

**Source builds after v0.1.1** handle the small `*` Paint adds to an edited title on the tested setup. If the tray still says **Name unreadable**, Discord can show **Currently Drawing** and the session timer can run. Detach the tab to give the watcher a native title. Project time starts when the watcher can identify the drawing. It cannot assign earlier unnamed time to a project.

## Run in the system tray

```powershell
.\csp-presence.exe -tray
```

Click the logo near the clock or look under **Show hidden icons**. Reopen the menu to refresh it. The current source build separates three readings without showing document names.

| Tray row | What it measures |
|---|---|
| **This session** | The current uninterrupted drawing period. If focus moves away, **Last session** retains that period while the same canvas stays identified. Returning starts a fresh session. |
| **Project total** | All tracked time for the recognized drawing, including this session and earlier days. Hiding Discord activity leaves local tracking running. |
| **Today** | Tracked time for all projects since local midnight. The counts below it cover the same day. |

The v0.1.1 download shows today's summary only. An unreadable name or an excluded default name still allows a session timer. The tray explains why no project total is available.

| Menu item | What it does |
|---|---|
| **Hide Discord activity** | Clears this app's presence while local tracking continues. Uncheck to start a fresh public timer. Shared project totals still include time tracked while hidden. |
| **Pause watcher** | Clears presence and stops counting. Only Paint process checks continue. |
| **Resume watcher** | Checks Paint again and respects your existing Hide setting. |
| **Exit CSP Presence** | Finishes the current session, clears activity and removes the icon. |

Hide and Pause reset when you restart. The packaged app starts in the tray by default. The command above forces tray mode even with an older configuration. For a console with logs, run `.\csp-presence.exe -tray=false | Out-Host`. Preview always uses console output.

## Save your settings

One-time flags apply to a single launch. For double-click and Windows sign-in, the app reads `%APPDATA%\CSPPresence\config.toml`. The [example file](config.example.toml) lists every option.

**1. Open your settings.** Run these commands from the extracted app folder. They create a copy of the example only if you don't already have a settings file.

```powershell
$folder = Join-Path $env:APPDATA 'CSPPresence'
New-Item -ItemType Directory -Force -Path $folder | Out-Null
$file = Join-Path $folder 'config.toml'
if (!(Test-Path -LiteralPath $file)) { Copy-Item .\config.example.toml $file }
notepad.exe $file
```

**2. Edit the existing lines.** For example, to run in the tray, recognize docked tabs and keep both names and dimensions off Discord, set these values under the matching headings. Keep each heading only once.

```toml
[general]
tray = true
title_ocr = true

[discord]
show_document_name = false
show_canvas_dimensions = false
show_project_time = false
```

**3. Save, check and restart.** After saving in Notepad, run the following command. If it prints `Configuration valid`, quit any existing copy and double-click the executable again.

```powershell
.\csp-presence.exe -check-config
```

An explicit flag overrides the file. For example, `-tray=false` brings the console back for one run. Use `-config "C:\path\config.toml"` to select another file or `-help` to list the flags.

### Start with Windows

Set `start_with_windows = true` under `[general]` and save the file. From the folder where you'll keep the executable, run both commands once.

```powershell
.\csp-presence.exe -startup apply
.\csp-presence.exe -startup status
```

This registers the executable and settings file for your Windows account. The app starts at your next sign-in and waits for Paint. Ordinary launches leave startup settings alone. To disable automatic startup or before moving the app, run `.\csp-presence.exe -startup remove` from the original folder.

If you prefer to launch the companion yourself and have it quit when Paint closes, use `.\csp-presence.exe -exit-on-close` or set `exit_when_csp_closes = true` under `[general]`.

## Privacy and sharing

Choose a command for one run, or change the corresponding setting for future launches. You can combine flags, for example `.\csp-presence.exe -tray -title-ocr -discord=false`.

| I want to… | PowerShell command | Saved setting |
|---|---|---|
| Track time locally without Discord | `.\csp-presence.exe -discord=false` | `[discord]` → `enabled = false` |
| Show Discord activity without saving history | `.\csp-presence.exe -tracking=false` | `[tracking]` → `enabled = false` |
| Use a public label such as **Drawing: Sketchbook** | `.\csp-presence.exe -project "Sketchbook"` | Command line only |
| Share the recognized canvas name | `.\csp-presence.exe -show-document-name` | `[discord]` → `show_document_name = true` |
| Share cumulative time while drawing | `.\csp-presence.exe -show-project-time` | `[discord]` → `show_project_time = true` |
| Use pseudonyms in new history | `.\csp-presence.exe -private-history` | `[tracking]` → `private_history = true` |

A public label can appear even when the canvas is unconfirmed. It overrides detected names on Discord and leaves local project totals unchanged. To hide dimensions, set `show_canvas_dimensions = false` under `[discord]`.

### Keep names out of new history

Private history replaces names with local pseudonyms, omits stored dimensions and disables automatic name sharing on Discord by default. Dates and durations remain readable. A manual `-project` label is still public. Public dimensions and cumulative time have separate switches.

Private history starts separate totals and leaves earlier records intact. Keep `%LOCALAPPDATA%\CSPPresence\history.key` safe and separate from database copies you share. Losing the key breaks the link to earlier private totals. Someone with both files may be able to guess project names.

### Share drawing details while keeping local pseudonyms

**Source builds after v0.1.1 only.** These settings can show **Drawing: Study** and **3500 × 4500 px · Total: 1h 23m** above the current session timer. Anyone who can see your activity may see the name of each recognized drawing. Edit the matching sections in your settings file and restart the watcher.

```toml
[general]
title_ocr = true

[discord]
show_document_name = true
allow_name_with_private_history = true
show_canvas_dimensions = true
show_docked_dimensions = true
show_project_time = true

[tracking]
enabled = true
private_history = true
```

- Paint supplies a display name, usually without the file extension. Turn off `show_document_name` to stop sharing it. The background card can include the name. Dimensions and totals appear only while drawing.
- For docked tabs, two complete title readings must agree on the size. Conflicting readings hide it. OCR can repeat the same mistake. Detach the tab for a native caption if fields are missing or incorrect.
- The total includes eligible time CSP Presence has recorded for that project, including previous sessions. A new tracked drawing shows `Total: <1m` from its first card. The app cannot recover hours spent before tracking began. An unreadable name or excluded project has no total.
- Before using v0.1.1 again, remove `allow_name_with_private_history` and `show_docked_dimensions`. Older versions reject unknown settings.

## Drawing history

CSP Presence stores session times, recognized display names and verified dimensions locally in `%LOCALAPPDATA%\CSPPresence\history.db` using SQLite. You don't need to install a database. Tracking continues if Discord disconnects.

- **Which drawings count?** Give each canvas a distinctive name. The app skips default names such as `Illustration1`, `Untitled` and `Canvas` unless you enable `-track-unsaved`. Paint doesn't reliably expose whether a canvas has been saved.
- **When does counting stop?** By default, only consecutive drawing readings count. Switching documents, losing recognition or returning after a long gap starts a new session. Optional `count_background_time` and `count_idle_time` under `[tracking]` can include time away from drawing.
- **How often is time saved?** The app saves progress every 60 seconds by default and when a session ends. A crash can lose up to about one checkpoint interval. Use `checkpoint_interval_seconds` under `[tracking]` to change it.

<details>
<summary><strong>Keep totals together after Save As</strong></summary>

Paint often exposes only a display name. Two files called *Sketch* in different folders can share a total. A rename can split a project. For future sessions, assign the old and new names to one local ID under the existing `[tracking]` heading.

```toml
project_ids = { "Sketch" = "poster-01", "Final Poster" = "poster-01" }
default_name_patterns = ["イラスト*", "Sin título*"]
```

The optional second line adds patterns for default names in other languages. Explicit mappings take priority. With `-track-unsaved`, each detected visit to a default-named canvas gets a temporary ID. Losing recognition can start another visit.

For one launch, use `.\csp-presence.exe -local-project "Sketch=poster-01"`. For identically named files, assign different IDs on separate launches. The app cannot distinguish two identical docked names automatically.

Mappings match exact names ignoring case. IDs accept 1–64 letters A–Z, digits, underscores and hyphens. The ID stays local. Names in your settings or shell history remain readable.

</details>

<details>
<summary><strong>List, correct or delete past sessions</strong></summary>

Exit CSP Presence first and back up the closed database before editing. These commands work offline. The list shows saved names, so use `-history list -private-history` to hide them when sharing your screen.

In the current source build, **Duration** is the length of one session. **Project total** sums all closed sessions for that project ID across dates. It repeats on each row for that project.

```powershell
.\csp-presence.exe -history list

# Preview moving two sessions into one project
.\csp-presence.exe -history move -sessions 12,15 -to poster-01

# Preview deleting a session
.\csp-presence.exe -history delete -sessions 12
```

Replace the example numbers with IDs from the **Session** column. Review the dates and durations. To apply a change, repeat that command with the exact `-confirm` code the preview prints. Changes are permanent. A move affects only the selected sessions. Set a project mapping for future work. Deleting a record leaves any backup copies intact.

</details>

## Troubleshooting

### Discord accepted the activity but my profile is blank

**Discord connected** means the desktop client acknowledged a request. Only Discord controls who can see it. Check **User Settings → Activity Sharing → Share my activity**, the audience for your server and, if listed, the game's visibility in **Registered Games**. See [Discord's activity sharing guide](https://support.discord.com/hc/en-us/articles/7931156448919-Activity-Sharing-on-Discord-FAQ).

Check the **live profile** while Paint is open. The **Recent Activity** list shows history. A [gray status indicator](https://support.discord.com/hc/en-us/articles/211374998-What-do-those-colored-dots-next-to-my-avatar-mean) can mean Offline or Invisible. If you want others to see your activity, try Online.

If you use multiple Discord accounts, CSP Presence chooses one desktop connection and stays with that account until you exit. Switching accounts in Discord may leave the watcher connected to the previous account. To choose one, set `username = "your_username"` under `[discord]` in [your settings](#save-your-settings) and restart CSP Presence. Use the unique username instead of the display name. The value stays in your local settings in plain text.

To check one username without changing anyone's activity, replace `your_username` and run this command. It works even while the tray app is running. It verifies the local connection only.

```powershell
.\csp-presence.exe -check-discord -discord-user your_username | Out-Host
```

The console state `Unconfirmed` refers to canvas detection. The app still sends generic presence when Paint is running. See [docked tabs](#detect-docked-tabs) if you need drawing detection.

### Common problems

| Problem | What to try |
|---|---|
| No activity appears | Open Discord desktop and Paint itself. Check activity sharing, **Hide Discord activity** and **Pause watcher**. Run `.\csp-presence.exe -check-config` to catch settings errors. |
| Only **In Clip Studio Paint** appears | [Try docked tab detection](#detect-docked-tabs). Keep Paint in front with its title bar visible. A covered or unreadable title can leave the status generic. |
| Dimensions appear but the name and total are missing | Check [name and total sharing](#share-drawing-details-while-keeping-local-pseudonyms). If the tray says **Name unreadable**, the reader couldn't confirm the name. A floating tab usually provides a native title. |
| A second launch immediately closes | The first copy is still running. Check the hidden tray icons or minimized console. Quit that copy before changing launch options. |
| The app asks for an application ID | Use a configured package, [set an ID](#build-from-source) or run `.\csp-presence.exe -discord=false` for local tracking. |
| The timer runs but today's total is zero | Check that tracking is enabled and the drawing has a distinctive name. Reopen the tray menu to refresh. |
| The tray says **Discord clear unconfirmed** | Discord didn't acknowledge the request. Check your profile before assuming the activity disappeared. |
| History is unavailable | Check free disk space and write access to `%LOCALAPPDATA%\CSPPresence`. The app retries temporary database locks automatically. Restart after resolving persistent errors. |

See [known issues and workarounds](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/known-issues.md) for more on detection accuracy, tablet drivers and memory use.

**To uninstall**, remove the startup entry with `.\csp-presence.exe -startup remove` if enabled, quit CSP Presence and delete its extracted folder. Your settings in `%APPDATA%\CSPPresence` and history in `%LOCALAPPDATA%\CSPPresence` remain on this PC. Back them up before deleting those folders.

## Build from source

Use Windows x64 and Go 1.26 or newer. Open PowerShell in the repository folder containing `go.mod`. This builds a local copy and previews activity without a Discord application ID.

```powershell
go build -o bin/csp-presence.exe ./cmd/csp-presence
.\bin\csp-presence.exe -preview -duration 60s | Out-Host
```

For Discord publishing from source, create or select an application in the [Discord Developer Portal](https://discord.com/developers/applications) and copy its numeric **Application ID**. Use the name you want shown on Discord, such as *Clip Studio Paint*. Replace the placeholder below. The app uses [Discord desktop RPC](https://docs.discord.com/developers/discord-social-sdk/development-guides/setting-rich-presence#rich-presence-without-authentication) and needs no bot token or client secret.

```powershell
$env:CSP_DISCORD_APP_ID = "<APPLICATION_ID>"
.\bin\csp-presence.exe -tray
```

To follow the portable guide from a source build, copy `config.example.toml` into `bin` and open PowerShell there. For double-click launches, set `application_id` under `[discord]` in your [settings](#save-your-settings) or make a configured ZIP below. The app looks for `-discord-app-id` first, then `CSP_DISCORD_APP_ID`, then the settings file, then the ID embedded in the executable.

<details>
<summary><strong>Package a portable build and configure Discord images</strong></summary>

```powershell
.\scripts\build-release.ps1 -ApplicationId "<APPLICATION_ID>"
Get-FileHash -Algorithm SHA256 .\dist\csp-presence-windows-amd64.zip
```

The script creates the Windows executable, ZIP and matching `.sha256` file in `dist`. Distribute the ZIP and checksum together. The application ID is public and recoverable from the executable. The script also accepts `CSP_RELEASE_APP_ID`. Use `.\scripts\build-release.ps1 -Unconfigured` to omit the ID.

The Windows icon uses the included [logo](assets/csp_logo.png). For images on Discord, the application owner can upload the logo and optional [workspace image](assets/csp_workspace.jpg) to the application's Rich Presence assets. Set `csp_logo_asset_key` and `csp_workspace_asset_key` under `[discord]` to their exact keys. The workspace falls back to the logo. Leave both blank for text only.

</details>

<details>
<summary><strong>Run tests and diagnostics</strong></summary>

```powershell
go test ./...
go vet ./...

# Regenerate the Windows icon after changing assets/csp_logo.png
go generate ./cmd/csp-presence

# Measure the portable build with no other watcher running
.\scripts\measure-idle.ps1
.\scripts\measure-idle.ps1 -Tray

# Inspect Paint titles locally without publishing activity
go run ./cmd/csp-probe -once -discord-app-id=
go run ./cmd/csp-probe -title-ocr -duration 30s -discord-app-id=
```

The diagnostic probe can print private window titles and recognized names. Use the watcher's `-preview` mode for a name-free state log.

</details>

[Project documentation](https://github.com/Xeliia/csp-discord-presence/tree/main/.docs) · [Release verification](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/phase-5-release.md) · [Tray preview](https://github.com/Xeliia/csp-discord-presence/blob/main/.docs/phase-6a-tray.md)
