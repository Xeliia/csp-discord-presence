# Phase 2 — Document and workspace detection

Tested on Windows x64 with Clip Studio Paint PRO 4.0.3 on 2026-12-17. The [Phase 0 observations](phase-0-feasibility.md) still apply to the main Win32 caption. Separate floating windows exposed more useful metadata.

## Live observations

| Scenario | What Windows exposed | Decision |
|---|---|---|
| Main Paint window, one or two docked canvases | `CLIP STUDIO PAINT` and four unnamed accessibility panes | Unknown. The generic caption cannot prove an empty workspace. |
| Floating unsaved canvas | `Illustration (2160 x 3840px 600dpi 23.1%)  - CLIP STUDIO PAINT` | Use the focused canvas display name and dimensions. |
| Floating saved test canvas with an edit | `Probe* (2160 x 3840px 600dpi 34.7%)  - CLIP STUDIO PAINT` | Remove the star. The display name omits the file extension. |
| Docked test canvas, local OCR | Three readings agreed on `Probe` but misread some digits | Only use the name. Never use OCR sizes for presence or project identity. |
| Last canvas closed, local OCR | Three readings of `CLIP STUDIO PAINT PRO` | Report workspace only if no floating canvas is visible. |

The main class was `742DEA58-ED6B-4402-BC11-20DFC6D08040`. The floating canvas class added `-E583090D-0E1A-43a2-977A-5266782BDE30`. Both are version-specific observations. An unrelated foreground window, a modal dialog, a minimized window or an unrecognized class yields an unknown result. The detector never picks a document by enumeration order. Dirty status does not prove whether a document was ever saved.

## Privacy and fallbacks

1. Only inspect visible windows belonging to Paint in the current session. Prefer the native caption on the focused canvas. The hub and file dialogs cannot supply a name.
2. The user requested an opt-in local title-only OCR path for docked tabs. This narrow exception to the original screenshot restriction excludes the canvas. With `-title-ocr`, the reader checks the foreground Paint main window, its position and sampled [WM_NCHITTEST](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-nchittest) caption points. A missing title bar or failed check aborts recognition. It copies only the resulting horizontal band from the window DC. No full-window bitmap, desktop capture, saved image or remote service is used.
3. The embedded PowerShell helper sends the strip at three scales to the local [Windows OCR engine](https://learn.microsoft.com/en-us/uwp/api/windows.media.ocr.ocrengine). It receives pixels through stdin. The watcher caches the last digest and recognized text, checks again for changes during recognition and starts the helper at most once every five seconds. Missing language support, disabled PowerShell or a timeout leaves the document unknown.
4. A docked name needs at least two matching, structurally valid readings and no conflicting valid reading. Repeated recognition errors are possible. The workspace check requires three matching edition-only lines. Unknown is distinct from an empty workspace. Display names are hidden unless `-show-document-name` is enabled.
5. `-project "Sketchbook"` is an explicitly public, process-wide alias. It overrides automatic names and remains available when detection fails. The alias is not evidence of an open document. It must not be used for time tracking. The console probe prints diagnostic titles, while the watcher logs no document names.
6. A changed activity is sent over the existing pipe after the 15-second update interval. Rapid switches coalesce to the newest observation. Previous text may remain visible during this interval. Closing Paint or stopping the watcher clears immediately on detection.

## Verification and follow-up

Windows tests covered the real floating caption formats, path removal, rejected controls, focused-window selection, conflicting OCR output, unavailable title regions, workspace transitions, alias priority, UTF-8 limits, coalescing and update failure recovery. The isolated Windows pipe test checked publish, ping, update and clear. Live desktop checks used local readings only. No Phase 2 document text was published to a live profile.

To repeat locally, start the probe from the repository root, then focus Paint.

```powershell
go run ./cmd/csp-probe -discord-app-id= -title-ocr -duration 90s
```

Compare two docked tabs, detach one and switch focus, minimize Paint, then close the last disposable canvas. Allow a few seconds after each change. Verify a floating canvas reports native dimensions and OCR never reports dimensions. Test other display scales, locales, hidden title bars, long filenames, PSD/PNG captions and actual rapid switching before relying on coverage beyond this installation.

Phase 3 should preserve unknown readings separately from workspace and add idle and background behavior. No idle timer, per-project tracking or document path lookup was introduced here.
