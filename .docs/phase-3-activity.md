# Phase 3 — Focus, idle and Discord activity

Implemented and tested on Windows x64 with Clip Studio Paint PRO 4.0.3 on 2026-12-17. This milestone adds a timer for the current drawing period. SQLite and cumulative project time belong to Phase 4.

## Observation and state

- `internal/monitor` identifies Paint processes in the current Windows session and checks the foreground window and PID before and after window enumeration. If focus changes during the scan, the observation is inconclusive.
- `internal/document` associates a confirmed canvas with a window handle and PID. With another app in front, a matching floating caption can confirm the previous selection. A docked tab uses its last confirmed result while its Paint main window still matches. The watcher never runs title OCR in the background. A visible floating canvas at startup can establish that a canvas is open without disclosing a guessed name.
- `internal/activity` shares the probe's [GetLastInputInfo](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getlastinputinfo) reader. Unsigned subtraction handles the 32-bit tick counter wrapping. It reports elapsed time in the caller's Windows session and does not identify the input device or capture input contents.
- `internal/app` collects these readings and calls `monitor.EvaluateState` before throttling any Discord traffic. Confirmed Paint exit takes priority. The evaluator then distinguishes a confirmed workspace, a background canvas, a focused idle canvas and a focused canvas with recent input. Unknown titles, failed input checks and unavailable focus yield the generic fallback. A manually supplied label cannot create a drawing session.
- The default idle threshold is five minutes. `-idle-threshold` accepts a positive Go duration. Drawing means recent input with a recognized canvas focused. It cannot distinguish drawing strokes from other activity in Paint.

## Timer and publishing

The runner records when it first observes drawing on a particular PID, window handle and display name. It keeps that start across zoom changes, dimension changes and Discord reconnections. An interruption, a canvas change or an observation gap longer than three active polling intervals starts a new period on the next drawing sample. A clock adjustment backwards also restarts the timer.

Only Drawing includes a start timestamp in the [Discord RPC activity](https://docs.discord.com/developers/topics/rpc). Idle and Background omit it. The presenter compares visible fields and waits at least 15 seconds after an acknowledged publish or update on the same connection. The last observed state wins. A quick break still ends the old drawing period even if Discord never displays the intermediate state. Shutdown and confirmed Paint exit clear the activity without waiting for this interval.

## Verification

- Live local preview with an eight-second threshold and title OCR observed `CSPWorkspace → Drawing → Background → Drawing → Background → Drawing → Idle → Drawing`. The preview stopped after two minutes. No Discord activity was published during this check.
- An isolated Windows named pipe checked the drawing timestamp in the initial payload, a ping exchange, an idle payload without timestamps, and a final clear.
- Automated tests covered state precedence, idle threshold equality, unavailable input, clock wrapping, window changes, startup behind another app, stale selection invalidation, private names and aliases, cooldowns, reconnects, interrupted drawing periods, gaps and exit cleanup.
- Go tests, vet and CGO-disabled builds of both commands passed. Preview ran with an empty application ID. A zero idle threshold was rejected.

## Repeat locally

Stop the existing watcher, then run this from the repo root. The preview uses the same sampler and state evaluator as normal operation and never opens Discord IPC.

```powershell
go run ./cmd/csp-presence -preview -title-ocr -idle-threshold 8s -duration 2m
```

1. Start with an empty workspace and focus Paint. Open a disposable canvas, then move the pen or mouse.
2. Switch to a reference app for at least ten seconds. Expect Background regardless of inactivity. Return and interact with the canvas.
3. Keep Paint focused, lift the pen away and leave all devices untouched for 12 seconds. Expect Idle, then Drawing when input resumes.
4. Close the last canvas and, when work is saved, exit Paint. Expect workspace and then closed.

## Remaining limitations

The live check used a short threshold. The five-minute boundary was tested with simulated durations. Another account's view of the profile, other tablet drivers, Windows Ink and real sleep/resume still need manual checks. While docked tabs are in the background their identity is a last-known reading and can become stale if a tab changes without Paint receiving focus. Identical docked display names on the same main window cannot be distinguished. See the [Phase 2 log](phase-2-documents.md) for the opt-in OCR constraints. Never use a public alias or a Discord timestamp as the source of cumulative project time.
