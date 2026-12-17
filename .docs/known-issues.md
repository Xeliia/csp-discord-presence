# Known issues, workarounds and proposed fixes

Updated 2026-12-17 for the Windows x64 release candidate. The live Paint findings come from **Clip Studio Paint PRO 4.0.3** on one Windows installation. The last column in each table describes future work. See the [verification matrix](phase-5-release.md#verification-matrix) for tests already performed.

## Start here

- **No Discord status at all** — Start Discord desktop, check activity sharing and open Paint itself. Run `.\csp-presence.exe -check-config`. A successful check validates local settings and ID syntax. It cannot confirm the remote application's existence or visibility to other users.
- **Status says “In Clip Studio Paint” but no timer** — The process was detected. The watcher needs a confirmed canvas before it can attribute time. Try the local check below.
- **Wrong name or time** — Stop the watcher with Ctrl+C. Disable name sharing and run preview before resuming history. A public alias changes only Discord text.

From the folder containing the executable, with no other watcher running, try the following command. It reads the focused Paint title strip locally and never opens Discord or history.

```powershell
.\csp-presence.exe -preview -title-ocr -idle-threshold 8s -duration 90s
```

Focus a disposable canvas, switch to another app, return to Paint and stop interacting for 12 seconds. Expect Drawing, Background, Drawing, then Idle. An Unconfirmed reading means evidence was insufficient. Preview hides names. Avoid sharing raw probe output because it can contain document names.

## Recognition and privacy

| Issue and impact | Workaround today | Proposed fix and verification |
|---|---|---|
| Docked tabs have a generic Win32 caption on the tested version. An empty workspace can look identical to an open canvas. | Enable `general.title_ocr` if comfortable with local title recognition, or detach the tab into a floating window. Keep Paint restored and the title visible. | Retest Windows accessibility metadata on each supported CSP version. Prefer a title-only accessibility value if both empty and named states can be reliably distinguished. Keep the generic fallback. |
| OCR can fail or misread text with scaling, themes, localization, fast switches or overlapping windows. It temporarily starts a Windows PowerShell process. | Leave detected names private. Use a floating window for a native caption. If local OCR is unavailable, keep it off. | Test multiple DPI settings and languages with synthetic titles. Require repeated agreement across polls before creating a new project from a changed OCR name. Benchmark a direct Windows OCR integration to avoid helper startup. Keep the title-area checks. |
| Dimensions are missing on docked canvases. OCR confused digits in tests. | Use a floating canvas with a recognized native size. | Add verified caption fixtures for new formats. Keep ambiguous sizes hidden and never open artwork files to fill the gap. |
| Windows exposes the same display name for different files. A rename or Save As can split history. Different folders can merge into one total. | Use distinct project names. Do not assume `-project` changes the local history key. | Add a user-assigned local project identifier independent of the public label. Preview affected sessions and require explicit selection before linking, splitting or merging history. Test two identical names and one rename. |
| The edit star cannot establish save status. Default names like Illustration1 are skipped, including saved files using that name. Localized unsaved names may be counted. | Give the canvas a unique name before tracking. Use `-track-unsaved` only if shared totals for repeated names are acceptable. | Offer configurable default-name patterns and temporary IDs. Test save, discard and a new canvas reusing the old name. |
| Hidden names on Discord can still be saved locally. The SQLite file contains readable display names and timestamps. | Use `-tracking=false` for presence alone or `-preview` for neither history nor Discord. Treat the database and sidecar files as private. | Offer a local pseudonymous history mode and targeted deletion. Verify privacy with sample files, database inspection and captured test IPC payloads. |

## Timing and reliability

| Issue and impact | Workaround today | Proposed fix and verification |
|---|---|---|
| Drawing is estimated from focus and recent Windows input. Reading, hovering or typing can count. Some tablet drivers may fail to refresh the idle signal. | Tune the idle threshold and repeat the preview with just the pen. Leave background and idle counting off for conservative totals. | Compare Gaomon Wintab, Windows Ink, mouse and keyboard against timed activity. Collect only elapsed idle time. Never record strokes or input contents. |
| A background tab can be a last-known selection. Fast switches or a missed observation can cost one poll of time. | Return to Paint to refresh detection. Keep background counting and name sharing off if attribution matters. | Expire old background hints. Revalidate process, window and document on focus return. Test switches shorter than one poll. |
| A gap over three polling intervals ends a session. An abrupt exit can lose up to roughly one checkpoint interval. | Stop with Ctrl+C. Reduce `checkpoint_interval_seconds` for shorter loss windows at the cost of more writes. | Test actual suspend, hibernate and resume alongside the simulated gap tests. Verify that the next timer is fresh and downtime is absent. |
| SQLite can be locked or unwritable. The watcher warns and can continue without tracking until restart. | Stop other instances and check write access in `%LOCALAPPDATA%\CSPPresence`. Restart the watcher. Back up data before repairs and never delete a WAL file to clear a lock. | Retry transient lock failures with bounded delays and the same absolute checkpoint. Test a locked database, a full disk and successful recovery without double credit. |
| Discord updates are spaced by 15 seconds on a live connection. A brief state may be skipped. | Check the local preview first and allow a full update interval. | Keep only the latest desired activity. Test restart, closed pipe and rapid changes against a second observer account. |
| Startup opens a console. Explorer may cache an old icon and a terminal host can show its own icon. Moving the registered executable breaks the login path. | Minimize the console. Check the executable in Explorer. Run `-startup remove` before moving it, then `-startup apply` at the new location. | Verify registration, sign-in and removal on a disposable Windows account. Separate tray controls remain outside this milestone. |

## Discord setup and distribution

The publisher registers **one Discord application**. A configured ZIP includes the public numeric application ID. People trying that ZIP need Discord desktop and activity sharing, with no personal Developer Portal setup. The ID is visible in the executable. Keep secrets and tokens out of the build. Source builds and `-Unconfigured` packages still need an ID for presence. The command-line flag, environment variable and TOML setting override the packaged ID in that order.

[Discord's RPC guide](https://docs.discord.com/developers/discord-social-sdk/development-guides/setting-rich-presence#rich-presence-without-authentication) describes this desktop flow. Music Presence [chooses an application for the displayed player](https://github.com/ungive/discord-music-presence/issues/825) and offers a [custom application ID](https://docs.musicpresence.app/discord-presence/customization/) for custom text. CSP Presence needs only one default identity for Paint.

- **Unexpected display name or missing image** — Check for old overrides. Leave the TOML ID blank and remove an unintended environment override. Windows uses the logo embedded in the executable. Discord images use asset keys registered separately for the selected Discord application. The portal keys are unconfirmed, so the release defaults to text. The publisher can upload static assets once, verify them from a second account and then supply tested defaults for that ID.
- **Shared app removed or renamed** — All builds using that ID depend on it. An override can restore service. Keep ownership and asset records with the maintainer and smoke-test a clean profile before each release.
- **Distribution limits** — The current package is unsigned Windows x64. Publish a checksum alongside any future release and evaluate signing before wider distribution. Never ask users to disable Windows protections.

## Idle memory and performance

The original [Phase 5 sample](phase-5-release.md#dormant-performance) measured a 47.66 MiB average working set. That high reading did **not** repeat in the controlled comparison. It should not be used as the baseline for a claimed reduction to 9.62 MiB.

| Windows measurement | Previous Phase 5 build | Updated build |
|---|---:|---:|
| Mean working set, resident pages | 11.54 MiB | 9.62 MiB |
| Highest sampled working set | 11.55 MiB | 9.62 MiB |
| Mean private committed memory | 46.89 MiB | 46.04 MiB |
| Process CPU time over about 20 seconds | 31.25 ms | 46.88 ms |

Working set and private commit measure different things. The resident reduction in this pair was about **17%**. CPU samples were too short and coarse to infer an improvement. Both builds ran with a fresh local profile, tracking enabled, Discord disabled, a deliberately absent Paint executable and the default five-second dormant interval. The [measurement script](../scripts/measure-idle.ps1) waits two seconds and takes ten samples two seconds apart. It measures the watcher alone. It does not cover active OCR, a real drawing session or a long soak.

The watcher now defers SQLite until the first eligible project, except when a leftover WAL prompts startup recovery. Every database open checks unfinished sessions before granting credit. Paint exit closes the connection after the final save. The common ASCII process-name comparison uses stack storage. A benchmark for one unrelated name went from 24 bytes and one heap allocation to zero heap allocations. This is a single-name comparison, not the whole Windows snapshot.

Go symbol inspection found a 32 MiB static scratch buffer in both tested toolchains (Go 1.26.0 and 1.27.5). [Go documents this allocation](https://go.dev/doc/security/fips140). Its size does not prove all pages were resident or explain every fluctuation in the earlier measurement. No cryptography settings were changed.

**Next measurement** — Repeat on a clean machine after a real drawing session, then follow resident and private memory across an hour of open/close cycles. Measure the OCR helper separately. Compare later Go releases for changes to the buffer. Investigate sustained growth with heap profiles before changing the database driver or polling interval.
