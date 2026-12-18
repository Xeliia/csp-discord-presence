# Known issues, workarounds and proposed fixes

Updated 2026-12-18 for **v0.5 Windows x64**. Live testing was limited to **Clip Studio Paint PRO 4.0.3** on one Windows installation with a **Gaomon tablet using Wintab**. No other Paint version or edition, tablet setup or Windows Ink configuration has been verified. The [pen-only sample](phase-0-feasibility.md) showed idle resets during a short check. It cannot establish accuracy over a full drawing session.

See the [automated verification log](./quality-of-life.md), [verification matrix](phase-5-release.md#verification-matrix) and [tray preview checks](phase-6a-tray.md) for the distinction between automated tests and live desktop results.

## Start here

- **No Discord status at all** — Start Discord desktop, check activity sharing and open Paint itself. The current source build also detects the visible Clip Studio Start window on the tested setup. Run `.\csp-presence.exe -check-config`. A successful check validates local settings and ID syntax. It cannot confirm the remote application's existence or visibility to other users.
- **Start is running but the menu card is missing** — Restore the launcher and bring it to the front. Only the tested main window class and captions qualify. A hidden process, minimized window or helper does not qualify. Other launcher versions may expose different metadata. v0.1.1 monitors Paint only.
- **A name disappears after an edit** — A narrow `*` after a parenthesized date caused Windows OCR to drop the name even when the size was readable. The [source fix](phase-6a-tray.md#narrow-edit-marker-on-paint-pro-403) recovered the exact edited title on the tested setup. Other fonts or scales may still fail. If **Name unreadable** persists, detach the tab for a native caption. Time spent without a confirmed name cannot be assigned to a project later.
- **Status says “In Clip Studio Paint” but no timer** — The process was detected. The watcher needs a confirmed canvas before it can attribute time. Try the local check below.
- **Wrong name or time** — Stop the watcher with Ctrl+C or **Exit CSP Presence**. Disable name sharing and run preview before resuming history. A public alias changes only Discord text.

From the folder containing the executable, with no other watcher running, try the following command. It reads the focused Paint title strip and any configured Work time row locally and never opens Discord or history.

```powershell
.\csp-presence.exe -preview -title-ocr -idle-threshold 8s -duration 90s
```

Focus a disposable canvas, switch to another app, return to Paint and stop interacting for 12 seconds. Expect Drawing, Background, Drawing, then Idle. An Unconfirmed reading means evidence was insufficient. Preview hides names. Avoid sharing raw probe output because it can contain document names.

## Recognition and privacy

| Issue and impact | Workaround today | Current protection and remaining work |
|---|---|---|
| Docked tabs have a generic Win32 caption on the tested version. An empty workspace can look identical to an open canvas. | Enable `general.title_ocr` if comfortable with local title recognition, or detach the tab into a floating window. Keep Paint restored and the title visible. | Retest Windows accessibility metadata on each supported CSP version. Prefer a title-only accessibility value if both empty and named states can be reliably distinguished. Keep the generic fallback. |
| OCR can fail or misread text with scaling, themes, localization, fast switches or overlapping windows. It temporarily starts a Windows PowerShell process. | Leave detected names private. Use a floating window for a native caption. If local OCR is unavailable, keep it off. | New OCR names require two matching foreground polls on the same window. Unreadable strips back off to one attempt per minute. Scaled, multilingual and synthetic Windows OCR checks passed. Stable OCR mistakes remain possible. Evaluate a native implementation against the measured helper cost. |
| Windows OCR can omit a docked filename even when the rest of the title is visible. v0.1.1 may stay on **In Clip Studio Paint**. | Keep Paint focused with the title visible. Detach the tab to get a native caption if you need a project total. | The [source fix](phase-6a-tray.md#docked-canvas-follow-up-after-v011) recognizes repeated canvas metadata separately from the name. Unnamed canvases get a drawing timer without a project record. Switches between unnamed tabs can go undetected. |
| Dimensions are missing on docked canvases. OCR confused digits in tests. | Use a floating canvas for a native size. New source builds support [opt-in cross-checking](../README.md#share-drawing-details-while-keeping-local-pseudonyms) with `show_docked_dimensions`. | Two complete readings must agree and conflicting pairs suppress size. Repeated systematic errors are possible. OCR sizes never enter history. |
| The tray shows Drawing but the card omits the name or time. | Check `show_document_name` and `show_project_time`. Private history also requires `allow_name_with_private_history` for names. Allow one update interval with Paint focused. | Excluded or unidentified projects have no local total. A confirmed Paint reading works independently of history. Idle and background cards omit totals. |
| **Tracked** differs from Paint's Information palette. | [Set up Paint Work time](../README.md#show-paints-work-time) on a docked English row. Use preview to compare the reading with Paint. | **Tracked** covers local sessions only. The [v0.5 reader](phase-6a-tray.md#v05-paint-work-time) reads the displayed hours and minutes. It never estimates earlier time or adds it to history. |
| Work time disappears after a layout change or is incorrect. | Restore the panel, full row and window size or repeat setup. Cancel a mismatched reading. Forget the location or disable sharing if errors persist. | Label checks, foreground checks and repeated OCR reduce errors. Matching mistakes are possible. Other languages, floating palettes, high DPI and alternative themes need testing. Investigate a native accessibility value if a future Paint version exposes one. |
| Today differs from the session or project total. | Check the [time definitions](phase-6a-tray.md#session-and-project-totals) and reopen the tray menu to refresh. | Today includes all projects since local midnight. A project total spans days. A new session starts after a break. Time from unidentified sessions cannot be assigned retroactively. |
| Windows exposes the same display name for different files. A rename or Save As can split history. Different folders can merge into one total. | Use `-local-project "Sketch=client-a"` or `[tracking] project_ids` for future work. Use `-history move` to repair selected past sessions. | Mappings and previewed session moves are implemented. Tests cover separate runs for identical names, rename, split and merge. Identical docked names in one run remain indistinguishable. |
| The edit star cannot establish save status. Default names like Illustration1 are skipped, including saved files using that name. Localized unsaved names may be counted. | Give the canvas a unique name before tracking. Use `-track-unsaved` for a separate temporary ID per detected visit. | Custom `default_name_patterns` extend built-in exclusions. Reusing a name after a detected change gets a new ID. If the watcher misses a close and reopen between polls, it cannot distinguish them. An interruption can split one drawing across visits. |
| Hidden names on Discord can still be saved locally. The SQLite file contains readable display names and timestamps. | Use `-tracking=false` for presence alone or `-preview` for neither history nor Discord. Treat the database and sidecar files as private. | Use `-private-history` for pseudonymous new records. `-history delete` previews selected closed sessions. Database, sidecar and isolated IPC checks passed. Old history, backups and mappings in TOML may still contain names. |

## Timing and reliability

| Issue and impact | Workaround today | Current protection and remaining work |
|---|---|---|
| Drawing is estimated from focus and recent Windows input. Reading, hovering or typing can count. Some tablet drivers may fail to refresh the idle signal. | Tune the idle threshold and repeat the preview with just the pen. Leave background and idle counting off for conservative totals. | Compare Gaomon Wintab, Windows Ink, mouse and keyboard against timed activity. Collect only elapsed idle time. Never record strokes or input contents. |
| A background tab can be a last-known selection. Fast switches or a missed observation can cost one poll of time. | Return to Paint to refresh detection. Keep background counting and name sharing off if attribution matters. | Docked hints expire 30 minutes after the last focused reading in the background. Focus return rechecks the window and detector. Tests cover changed process IDs and short-lived candidates. Changes entirely between polls remain invisible. |
| A gap over three polling intervals ends a session. An abrupt exit can lose up to roughly one checkpoint interval. | Stop with Ctrl+C. Reduce `checkpoint_interval_seconds` for shorter loss windows at the cost of more writes. | Test actual suspend, hibernate and resume alongside the simulated gap tests. Verify that the next timer is fresh and downtime is absent. |
| A locked or full database can temporarily pause tracking. | Close conflicting writers or free space. Allow time for an automatic retry. For other failures, check permissions and restart. Never delete a WAL file to clear a lock. | Busy, locked and full errors retry with delays capped at 30 seconds. The prior checkpoint stays frozen. Tests passed with an actual SQLite write lock and a page limit simulating a full disk. Paused time is excluded. Exiting while still blocked can lose pending progress. |
| Discord updates are spaced by 15 seconds on a live connection. A brief state may be skipped. | Check the local preview first and allow a full update interval. | The presenter already keeps only the latest desired activity. Isolated IPC, closed pipe, reconnect and rapid changes are covered. Verify profile visibility with a second account before a stable release. |
| Older settings can still request console mode. Moving the registered executable breaks the login path. | Set `tray = true` in `[general]` or remove the old `tray = false` line. Run `-startup remove` before moving the program, then `-startup apply` at the new location. | The portable build now uses the Windows GUI subsystem. Verify actual sign-in and removal on a disposable Windows account. |

## Windows tray preview

| Symptom | Workaround | Verification and follow-up |
|---|---|---|
| The icon seems to be missing. | Look in the hidden icons near the clock. Stop the original watcher before relaunching with `-tray`. Use `-tray=false` for console diagnostics. | Registration failure reports an error and exits. The app tries to restore its icon when Explorer recreates the taskbar. It exits if that fails. Verify a real Explorer restart and different display scales. |
| Hide or Pause was selected but Discord still shows an activity. | Reopen the menu to check the connection. If it says **Discord clear unconfirmed**, check the profile directly. Use `-discord=false` for a local-only launch. | A reading or Discord request already in progress can delay the clear. Tests cover a click during observation, failed acknowledgment and resume. Verify disconnects with a live second account. |
| Time still counts while hidden or publishing returns after restarting. | Use **Pause watcher** to stop both. Set `enabled = false` under `[discord]` for a persistent opt-out. Use `-private-history` for local pseudonyms. | Hide and Pause last for one watcher run. Unhiding resets the public timer. Opted-in project totals include locally counted hidden time. |
| Today looks stale or unavailable. | Reopen the menu to refresh. Check for disabled tracking, unrecognized canvases or storage warnings. | The menu reads local timing data only on demand. Tests cover a missing database, midnight boundaries and unsaved progress. Check responsiveness with large histories before enabling by default. |

## Discord setup and distribution

**A successful connection can still leave a blank profile.** In v0.1, the log said “Discord presence active” after a matching IPC reply. v0.1.1 labels this as a desktop acknowledgement. Check [Discord activity sharing](https://support.discord.com/hc/en-us/articles/7931156448919-Activity-Sharing-on-Discord-FAQ) and confirm the intended account. The app cannot read profile visibility from this reply. See [v0.1.1 verification](./phase-6a-tray.md#v011-update).

**Several Discord accounts on one PC.** Automatic selection uses a single desktop connection. It cannot tell which account you consider your main. To choose one, set `username` under `[discord]` and restart the watcher. Run `.\csp-presence.exe -check-discord -discord-user your_username | Out-Host` to check that account without publishing. In v0.1.1 a stalled first connection can block selection. The [source fix](phase-6a-tray.md#connection-follow-up-after-v011) tries other connections while waiting for a reply.

The publisher registers **one Discord application**. A configured ZIP includes the public numeric application ID. People trying that ZIP need Discord desktop and activity sharing, with no personal Developer Portal setup. The ID is visible in the executable. Keep secrets and tokens out of the build. Source builds and `-Unconfigured` packages still need an ID for presence. The command-line flag, environment variable and TOML setting override the packaged ID in that order.

[Discord's RPC guide](https://docs.discord.com/developers/discord-social-sdk/development-guides/setting-rich-presence#rich-presence-without-authentication) describes this desktop flow. Music Presence [chooses an application for the displayed player](https://github.com/ungive/discord-music-presence/issues/825) and offers a [custom application ID](https://docs.musicpresence.app/discord-presence/customization/) for custom text. CSP Presence needs only one default identity for Paint.

- **Unexpected display name or missing image** — Check for old overrides. Leave the TOML ID blank and remove an unintended environment override. Windows uses the logo embedded in the executable. Discord images use asset keys registered separately for the selected Discord application. The portal keys are unconfirmed, so the release defaults to text. The publisher can upload static assets once, verify them from a second account and then supply tested defaults for that ID.
- **Shared app removed or renamed** — All builds using that ID depend on it. An override can restore service. Keep ownership and asset records with the maintainer and smoke-test a clean profile before each release.
- **Distribution limits** — The current package is unsigned Windows x64. The build now emits a `.zip.sha256` file. Distribute it alongside the archive and evaluate signing before wider distribution. Never ask users to disable Windows protections.
- **Canvas Preview limits** — Docked **Canvas Area** bounds depend on Paint's window size (`±4 px`) and panel layout; resize or rearrange Paint and run **Update Canvas Area…**. The bottom-right CSP logo badge (`small_image`) only renders when `csp_logo_asset_key` (or build-time `defaultLogo`) is set to an uploaded Developer Portal asset key. Free Supabase projects pause after 7 days of zero activity and can be restored from the Supabase dashboard.

## Idle memory and performance

The original [Phase 5 sample](phase-5-release.md#dormant-performance) measured a 47.66 MiB average working set. Repeated measurements on later builds averaged ~9.6–10.5 MiB resident in console mode and ~15.6–16.3 MiB in tray mode.

### v0.9 performance optimization & benchmark (2026-12-19)

| Measurement (`dist/csp-presence.exe`) | Pre-optimization v0.9 | Optimized v0.9 | Change |
|---|---:|---:|---|
| Stripped executable size | 14.24 MiB | 12.05 MiB | -2.19 MiB (-15.4%, 128×128 UI icons) |
| Mean working set, console idle (`measure-idle.ps1`) | 10.43 MiB | 10.47 MiB | ~flat (20.12s, 10 samples) |
| Mean private committed memory, console idle | 49.24 MiB | 46.91 MiB | -2.33 MiB |
| Mean working set / private commit, tray idle (`-Tray`) | — | 16.31 MiB / 47.78 MiB | 15.625 ms CPU (0.078% of 1 core) |
| `BenchmarkSyntheticOCR` (`24px` / `36px` / `22px`) | 416–701 ms/op (138–157 KiB, ~510 allocs) | 30.35–52.48 ms/op (4.8–6.7 KiB, 28–32 allocs) | **11–21× faster** (persistent idle-reaped worker) |
| `BenchmarkProcessName/compare` | 26.82 ns/op (0 B, 0 allocs) | 19.78 ns/op (0 B, 0 allocs) | -26% CPU time, zero heap allocs |
| `BenchmarkEncodeSnapshotJPEG` (1920×1080 → 1280px) | 53.66 ms/op (8.42 MiB, 921,618 allocs) | 37.43 ms/op (4.74 MiB, 18 allocs) | **-99.998% allocs** (`*image.RGBA` fast path) |
| `BenchmarkEncodeThumbnailPNG` (1920×1080 → 512px) | — | 49.04 ms/op (2.24 MiB, 39 allocs) | Default PNG pass + tight stride loop |

Key optimizations applied in v0.9:
- **Embedded UI assets:** `assets/ui_app_logo.png` (34.7 KiB) and `assets/ui_csp_logo.png` (15.2 KiB) serve the Settings UI while full-resolution assets stay in `rsrc_windows_amd64.syso` and Discord Developer Portal assets.
- **Persistent Windows OCR helper (`ocr.ps1` / `TitleReader`):** Replaced per-read `powershell.exe` process spawns with a lazily launched framed worker that disposes `SoftwareBitmap` handles after each call and auto-exits after 45 seconds idle (or when Paint exits), alongside reusable GDI pixel scratch buffers.
- **Zero-allocation dormant process polling:** Cached the current Windows session ID once via `sync.Once`, eliminated per-poll slice/map allocations when Paint is closed, and moved window class/title reads onto stack buffers.
- **Timer & preview cleanup:** Reused a single `time.Timer` in `Runner.Run`, paused background Settings UI polling while `document.hidden`, and added `debug.FreeOSMemory()` after large Paint window capture operations.

**Next measurement** — Measure long-running memory stability across a multi-hour live drawing session with `title_ocr` and Discord enabled, and tag an updated release build when ready.
