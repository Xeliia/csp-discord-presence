# Phase 6A — Windows tray preview

Implemented on Windows x64 on 2026-12-17. The [Phase 5 release checklist](phase-5-release.md#verification-matrix) is still open. The original v0.1 tray was opt-in. The [v0.1.1 update](#v011-update) changed the default. Workflow tags, buttons, exports and installation are outside this milestone.

## v0.5 Paint Work time

On 2026-12-18 the release gained an optional reader for the [Information palette](https://help.clip-studio.com/en-us/manual_en/210_file/Information_Palette.htm). Paint keeps its own per-canvas work time, including eligible periods before the companion was installed. Earlier cards called the companion's local counter `Total`. A user could see less than one minute despite having worked on a drawing for over a day.

- **Setup.** Windows accessibility exposed unnamed panes on PRO 4.0.3. The user explicitly selects a single English Work time line with the [tray shortcut](../README.md#show-paints-work-time). Windows registers Ctrl+Shift+F8 for at most 60 seconds during selection. The program samples the pointer location on that command and checks Paint ownership, focus, window geometry and the expected palette background before reading the line. The user confirms the reading before saving. The shortcut is released on selection, timeout, pause or exit.
- **Scope.** In addition to the existing optional title strip, the user authorized a 176 × 19 line on the docked Information palette. The watcher saves relative geometry and hashes of the label in `%LOCALAPPDATA%\CSPPresence\work-time.json`. It first checks sample points on the W, then verifies the label fingerprint. It never scans the window for a matching row. A changed layout needs setup again. No content from the drawing file, screenshots, names or totals enter the calibration file.
- **Recognition.** Close the blank gap between the label and the digits in memory. Reuse the Windows OCR helper at three scales. Require matching labeled hour and minute values from at least two lines. Reject conflicting valid readings and minutes above 59. Check the row and title again after OCR. Reuse a confirmed result for an unchanged row digest. New work-row OCR calls are spaced at least ten seconds apart.
- **Timing.** The sampler attaches the reading after foreground document confirmation. Changing the palette value does not change the canvas identity, restart the session timer or seed local history. The tray shows **Paint Work time**, **This session**, **Tracked here** and **Today** independently. When time sharing is enabled, Discord shows **Work time** only during drawing. A missing configured reading suppresses that field. With no configured row, **Tracked** identifies the companion's own total. These labels supersede references to **Project total** or **Total** on earlier tray and card versions below.

### Verification on Windows x64

The English PRO 4.0.3 row read 28h 11m and later 28h 12m. The saved location reproduced the new reading after reload. One OCR pass took about 325 ms and an unchanged check took about 2 ms on this PC. An isolated watcher using a real focused title and row, a temporary private database and simulated Discord returned the name, session start and `3500 × 4500 px · Work time: 28h 12m`. The new local project independently had zero elapsed time. The packaged preview also confirmed 28h 12m while idle. No live Discord activity was sent for these checks.

Go tests, vet, the five synthetic title fixtures and the optional Windows tray lifecycle test passed. Automated cases cover an advancing minute, unavailable values, privacy switches, independent history, local calibration storage and removal, and the setup menu entry. The earlier named Discord card was visible before this change. The new card still needs viewing from another device. Repeat the shortcut and confirmation flow manually, then change palette tabs, return, switch drawings, resize Paint, recalibrate and forget the location. Test additional scales, fonts, display languages and installations before expanding the compatibility claim.

## v0.1.1 update

The portable executable uses the Windows GUI subsystem and opens in the tray by default. An explicit `tray = false` in an older file still requests a console. CLI diagnostics reuse an existing terminal or redirected output. Explorer launches report startup errors in a dialog if no error stream exists. No Windows startup entry is added automatically.

A reconnect in v0.1 could use a different Discord account. The new watcher matches an optional `[discord] username` or `-discord-user` against the local READY event, then pins the numeric account ID in memory for the run. Nonmatching connections receive no activity or clear. The console distinguishes desktop acknowledgement from profile visibility. `-check-discord` performs only a handshake.

Verification on Windows x64 covered the GUI subsystem in the packaged executable, default tray registration, timed exit, the console override and preview in an isolated profile. The full Go suite and vet passed. Ten repeated simulated multi-account tests covered reordered connections, account renames and an unavailable target. A live handshake matched the requested username without setting activity. Visibility from another account remains unverified. The original desktop checks below still apply.

## Connection follow-up after v0.1.1

Some local Discord connections accepted a pipe but failed to return READY before timeout. In automatic mode v0.1.1 could retry the same stalled connection indefinitely. This can prevent a connection. It does not explain a blank profile after a successful activity acknowledgement.

The source build now gives the first available connection 250 ms to respond before starting another handshake. A failed or mismatched reply advances the search immediately. Only the first matching account gets the activity. The watcher retains that account across reconnects and closes late replies without sending an activity or clear. Nothing changes in the published v0.1.1 ZIP.

On Windows x64, six repetitions of the stalled and multi-account pipe tests passed. The full Go suite, vet and synthetic title recognition at 24 and 36 pixels passed. A local `-check-discord` completed in 387 ms without sending an activity. This checks the connection only. Verification of a live profile from a second account remains open.

## Docked canvas follow-up after v0.1.1

On 2026-12-18 the Discord card was visible with the generic **In Clip Studio Paint** line. A local check of a 22-pixel verified title strip found three OCR lines. None matched the full project title grammar. Synthetic tests reproduced a missing filename and an opening parenthesis read as a digit.

The source build interpolates small glyphs before contrast adjustment. If the name is missing or inconsistent, two readings of Paint's pixel, DPI, zoom and application suffix can establish an unnamed canvas. Two consecutive focused polls must still agree. Only a reliable name can start a project record. Dimensions still require a native caption. An unidentified switch between two unnamed tabs on the same window can keep the session timer running across tabs.

When the first poll has a pending canvas, the watcher waits one poll before its first publish so the generic fallback won't occupy the 15-second update interval. The tray shows the current drawing period at menu open and explains when an unreadable name prevents project tracking.

**Verification.** Synthetic 22, 24 and 36 pixel Windows OCR fixtures exercise small and regular titles. An isolated watcher test checks the first drawing payload, timestamp, no project record and the background card. For a live check, focus a docked tab with title recognition enabled. After two polls, reopen the tray and look for Drawing. Allow one update interval for an existing Discord connection. Check the card from another device while keeping Paint focused. Switching to Discord on this PC should instead produce Canvas open. Live confirmation of the revised drawing card remains open.

## Sharing drawing details after v0.1.1

The [drawing settings](../README.md#share-drawing-details-while-keeping-local-pseudonyms) separate Discord consent from local storage. Existing private configurations continue hiding names. Both name switches are required to override that protection. The tracker still uses its existing keyed pseudonyms and project totals, with no migration or change of key.

The opt-in docked size check requires at least two complete numeric size, DPI, zoom and Paint suffix readings from the scaled title strip. Any conflicting numeric size suppresses the field. Only the drawing card can include these dimensions. They never enter SQLite, and changes in size confidence do not interrupt a named drawing period. Recognition can repeat the same error across scales.

On Windows x64 the synthetic 22, 24 and 36 pixel titles yielded the expected sizes. The smallest title lost the name. A separate integration test used an isolated SQLite file and simulated Discord client to verify a shared name, dimensions, prior project time and session start alongside pseudonymous storage. The live drawing and background states were reported working before this update. The combined fields remain unverified on a live profile. For manual verification, compare the focused card from another device against the Paint title and a known eligible project. Check that the total resumes across visits and the session timer restarts.

## Clip Studio Start and edited titles

On 2026-12-18 the current source build gained a **MainMenu** state. A top-level `CLIP STUDIO` window of class `5704E805-3428-4095-8D0D-77ED48B10F70` was visible alongside six helper windows in the same launcher process. The watcher checks the process, class, caption, visibility and minimized state. Launcher windows never enter the Paint document detector. No recent project tiles are scanned.

A local five-second preview on Windows x64 reported `MainMenu` while Paint was closed. With Paint running, Start takes priority only in the foreground. MainMenu receives no drawing timestamp, name, dimensions or project total. Closing Paint finishes history even if Start is still visible. One-shot mode still exits after Paint closes. Simulated lifecycle tests cover both modes, including clearing the old project. The [presence layout](final-project-plan.md#state-by-state-presence-layout) keeps the canvas label on the first line during drawing, background and idle states.

The earlier synthetic 22-pixel failure was reproducible by appending Paint's edit asterisk to a name ending in a parenthesized date. Windows OCR dropped the filename while reading the size. The reader now filters a single isolated, raised star shape before the size block from its in-memory copy. It leaves ambiguous shapes alone. Agreement across readings and foreground polls still applies. No changes are made to Paint or the document.

All five synthetic OCR cases recovered the expected names and dimensions on this PC, including the same name with and without the edit marker. The first implementation still missed a narrower asterisk in Paint.

### Narrow edit marker on Paint PRO 4.0.3

On 2026-12-18 the live docked title passed all three OCR readings while saved. After an edit, all three readings lost the name but retained the dimensions. The four-pixel-wide asterisk had its stem on the left of the two center columns. The reader now checks either center while still requiring a crossbar, a matching fork and a gap. The checks for conflicting names and dimensions remain in place.

With the asterisk visible, two foreground polls confirmed the exact expected title and 3500 × 4500 dimensions. This local check used only the verified title strip. Go tests, vet and the five Windows OCR fixtures passed. An isolated SQLite test with a simulated Discord client checked that a dated title resumed the same private project, produced a named card with dimensions and prior time, and kept both timers after saving.

The combined card still needs a live profile check. With name, size and total sharing enabled, focus a disposable dated canvas, edit it and save. Check **Project total** after each change. Compare the card from another device while Paint stays focused, allowing 15 seconds for updates. Switching to another app on the same PC can change the activity to **Canvas open**.

## Session and project totals

Phase 4 already stored project totals in SQLite. The tray now shows a local **This session** timer and **Project total** across days, separately from **Today** across all projects. The watcher uses the stored prior total plus live time once, even after a checkpoint. It remembers the last session and total when opening the menu moves focus away from the same canvas. Losing the canvas, switching projects or pausing clears that view. Hide continues local timing and resets only the public timer.

An eligible project with zero accumulated time can show `Total: <1m` on its first Discord card. An excluded or unidentified canvas has no project total. The history list now displays the sum of closed sessions per project ID alongside individual durations and continues to honor private labels. This requires no schema change.

An isolated Windows test recorded 70 seconds, closed the store, reopened it after local midnight with the same private identity and recorded another 70 seconds. The second session and day each showed 70 seconds and the project showed 140 seconds. The test also checked focus loss, switching projects, excluded names and the first Discord card. Additional tests cover hiding Discord, private history output and independent menu rows. To verify interactively, time a named drawing, switch to a second project, exit the watcher and return to the first drawing. Check that only its project total resumes.

## Original v0.1 behavior

Run `.\csp-presence.exe -tray` from the extracted ZIP or add `tray = true` under the existing `[general]` heading in the settings file. A second launch leaves the existing watcher alone. Exit that watcher before changing modes. No sign-in setting is changed by enabling the tray.

Open the logo near the clock to see activity, Discord status and today's local history. Windows may place it under **Show hidden icons**. Changes appear the next time the menu opens.

| Action | Discord | Local behavior |
|---|---|---|
| Hide Discord activity | Clears this app's presence and suppresses reconnects. Showing activity again starts a new public drawing timer. | Tracking continues according to the existing settings. Shared project totals still include time counted while hidden. |
| Pause watcher | Clears this app's activity. | Ends the session at the last confirmed reading. Checks processes at the dormant interval without new title, OCR or idle reads. Exit on Paint closure still works. |
| Resume watcher | Honors the existing Hide choice. | Rechecks Paint and starts a new interval when eligible. The paused gap contributes zero. |
| Exit CSP Presence | Requests a clear and closes the connection. | Uses the same shutdown path as Ctrl+C, finishes tracking and removes the icon. |

Hide and Pause last for one run. For a persistent opt-out, disable Discord in the settings file. Hide is independent of [private history](../README.md#keep-names-out-of-new-history). Turning Discord off removes the Hide command. With tracking disabled, the menu skips the database entirely.

## Implementation

- [Native tray](../internal/tray/tray_windows.go) uses the embedded multi-size logo, [Shell_NotifyIconW](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shell_notifyiconw) and [TrackPopupMenu](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-trackpopupmenu) on one Windows message thread. It adds no new Go module or service. The hidden window listens for taskbar recreation. If the icon cannot be restored, the watcher shuts down to avoid running without accessible controls.
- A dedicated console can briefly appear before successful registration. Only a console with this process as its sole client is detached. Initial registration failure keeps console mode available. Use `-tray=false` for diagnostics. Preview and maintenance commands bypass the tray.
- [Controls](../internal/app/controls.go) communicate with the [runner](../internal/app/runner.go) through a locked status snapshot and a wake signal. A click wakes a sleeping poll. A title read or IPC request in progress can delay the change. A clear bypasses the normal update interval. The menu reports an unconfirmed clear if Discord fails to acknowledge it.
- [Today's totals](../internal/storage/today.go) use a separate read-only SQLite connection only when the menu opens and the database exists. The query reads session and project IDs, start times and credited durations. The current session uses the larger of the last checkpoint and the live elapsed duration. Each interval is clipped to local midnight and the current time. Only positive intervals and distinct credited projects count. No document names, paths or raw errors appear in the menu.

## Verification

- The Go suite and vet passed with CGO disabled. Tests cover Windows structure sizes, native menu flags, command dispatch, settings precedence, privacy during tracking, pause during a title read, failed clears, exit during observation, wake-up during a long sleep, and Paint closure while paused.
- The optional Windows check registered and removed the embedded icon twice. Each cycle delivered a simulated `TaskbarCreated` message only to the test process's window and re-registered the icon. The four watcher control tests also passed ten consecutive runs.
- SQLite fixtures covered a missing database, Unicode paths, more than one session per project, a running session spanning midnight and a newer checkpoint than the menu snapshot. Opening stats left the running session writable.
- Both local programs built. The configured portable executable started in tray mode in an isolated profile with a nonexistent Paint process and Discord disabled. Timed exit worked. Preview stayed in the console. The five ZIP entries included the two original assets, and the executable and ZIP checksum matched.
- No live Discord activity, real drawing session, user history or sign-in registration was needed.

To repeat the optional native check on an interactive desktop, run from the repository root. This briefly adds the test icon twice.

```powershell
$env:CSP_TRAY_INTEGRATION = '1'
try { go test -count=1 -v -run TestWindowsTrayLifecycle ./cmd/csp-presence }
finally { Remove-Item Env:CSP_TRAY_INTEGRATION }
```

## Idle memory

Each run used the same stripped x64 preview build, a temporary profile, no Discord, an absent Paint process, default tracking and a five-second dormant interval. The [script](../scripts/measure-idle.ps1) took ten samples two seconds apart after a two-second warmup. Results are in launch order.

| Run | Mode | Mean resident MiB | Mean private commit MiB | Process CPU ms |
|---|---|---:|---:|---:|
| 1 | Console | 47.68 | 46.73 | 31.25 |
| 2 | Tray | 15.66 | 47.48 | 15.63 |
| 3 | Tray | 15.58 | 47.30 | 15.63 |
| 4 | Console | 9.83 | 46.41 | 31.25 |
| 5 | Tray | 15.71 | 47.45 | 31.25 |
| 6 | Console | 9.73 | 46.12 | 31.25 |

Tray mode used about 6 MiB more resident memory than the two later console runs. The first console reading is close to the earlier [47.66 MiB sample](known-issues.md#idle-memory-and-performance). Launch order alone cannot establish the cause. Private commit measures a separate allocation cost. These short samples cannot establish CPU differences or long-term memory behavior.

```powershell
.\scripts\measure-idle.ps1
.\scripts\measure-idle.ps1 -Tray
```

## Remaining desktop checks

1. In a disposable Windows profile, double-click the v0.1.1 executable. Verify no terminal opens, the icon is legible at different scales, mouse and keyboard activation work, and dismissal returns focus.
2. Verify a real Explorer restart restores the icon. Repeat on sign-in with the optional startup entry. Confirm the icon disappears on Exit and after a timed run with the menu open.
3. With a disposable canvas and a separate observer account, check Hide, Pause, Resume and Exit. Confirm the profile clears, the timer restarts after showing activity, only the expected intervals count and the menu contains no names.
4. Measure longer idle periods after real recognition and large histories. Check whether menu opening remains responsive. Keep the existing release checks open until these observations are available.
