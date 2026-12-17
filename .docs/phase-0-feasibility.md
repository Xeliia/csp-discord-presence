# Phase 0 — Windows feasibility log

Live session on 2026-12-17 with Paint 4.0.3, a Gaomon tablet configured for Wintab, Discord desktop and Go 1.26.0 on Windows x64. Only the window captions reported by Windows are listed here.

## Paint and hub

- Paint ran as `CLIPStudioPaint.exe`. The installed hub launcher points to `CLIPStudio.exe` (also 4.0.3). Both are visible to the probe, but only the former counts as Paint. Exclude `CLIPStudioUpdater.exe`.
- The focused Paint window had class `742DEA58-ED6B-4402-BC11-20DFC6D08040`. Several auxiliary windows had longer classes with the same prefix and empty titles. Treat the class as an observation specific to this version.
- The Save dialog took focus under the same PID with class `#32770` and title `Save`. Its folder toolbar is private and does not establish the current file. The probe skips dialog descendants.

## Document metadata

| Scenario | Observed main caption | Notes |
|---|---|---|
| Launch before the test drawing | `CLIP STUDIO PAINT` | Repeat after closing the last canvas to isolate workspace behavior. |
| Unsaved canvas with pen marks | `CLIP STUDIO PAINT` | User confirmed a canvas remained open. Visible child captions were empty. |
| During Save and after creating `Probe.clip` | `CLIP STUDIO PAINT` | No filename, path, dimensions or dirty marker appeared. |
| Clean vs. edited after saving | Pending | The exact edit time was not independently confirmed. |
| PSD/PNG, switching tabs, floating canvas | Pending | Compare with the main window restored and foreground. |

A separate Windows accessibility check exposed no document or tab name in the sampled tree. A direct top-level `WM_GETTEXT` query also returned the generic title. [GetWindowTextW has limitations across processes](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getwindowtextw). Paint's [visible title bar](https://help.clip-studio.com/en-us/manual_en/060_pc/Interface.htm) can differ from the caption Windows exposes.

**Decision for v1** — Omit dimensions unless a reliable read-only source is demonstrated. A generic caption alone cannot establish whether a document is open. Do not invent a project name, assume an empty workspace, or infer a path from the last Save dialog. No canvas pixels or file contents are needed for these checks.

## Idle signal

`GetLastInputInfo` advanced through quiet periods and reset during the user-reported pen-only test with Paint focused. One sampled sequence went from 16,937 ms to 453 ms, then as low as 47 ms. This supports trying the signal on Gaomon/Wintab. The API does not identify the device, and the precise stroke times were not logged. Repeat with sustained strokes before using it for attribution. Mouse and keyboard were not separately isolated. Windows Ink remains untested.

## Discord desktop

The local application ID worked on `\\.\pipe\discord-ipc-0`. The client received `READY`, a matching `SET_ACTIVITY` acknowledgement for fixed test text, then a matching clear acknowledgement after 16 seconds. No art, document title or path was sent. See the [Discord RPC reference](https://docs.discord.com/developers/topics/rpc). The public key is unnecessary for this test.

The two local reference images have no confirmed Developer Portal keys. The trial did not establish maximum field lengths, rate limits, visibility to another account or recovery after restarting Discord. Keep the project’s conservative limits until tested.

## Repeat the remaining checks

Use a normal PowerShell window in the same interactive desktop session as Paint. The sandbox can see processes while missing desktop windows and the Discord pipe.

```powershell
# Local captions only. An empty ID overrides any CSP_DISCORD_APP_ID.
go run ./cmd/csp-probe -discord-app-id= -children -duration 2m -interval 500ms

# Optional visible test, then clear automatically.
go run ./cmd/csp-probe -discord-app-id "<APPLICATION_ID>" -duration 16s
```

1. With Paint restored, compare no canvas, a new canvas, a saved test canvas and one subsequent edit. Leave each state unchanged for five seconds. Use disposable names and avoid sharing raw logs.
2. Switch between two canvas tabs. Detach one into a separate movable window and repeat. Check a PSD or PNG the same way.
3. With Paint focused, leave all devices untouched for five seconds, draw with only the pen for ten seconds, then lift it away for five seconds. Look for idle time rising, resetting repeatedly, then rising again. Repeat for other input modes as available.
4. The probe makes a single connection. To check availability across a manual Discord restart, run the no-ID probe with `-once` before, during and after the restart.
