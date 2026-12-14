# v2.0.1 Windows acceptance tests

Compile checks do not replace Windows runtime tests. Exit other viewer instances before testing unless testing multiple windows. Test normal and `--debug` launches of the same binary on Windows 11 x64.

## v2.0.1 focused acceptance checks

- Start with a visible camera frame, open the right-click menu over the client area, choose Copy visible screen area [S], wait for capture and paste into Paint. Repeat at least 20 times with Windows menu fade enabled; there must be no popup ghost. Compare keyboard S, all window styles, opacity, and clipboard view. Reopen the popup during the settling period; capture must wait until it closes and settles. Check closing while capture is pending and repeated S/menu commands. The screen still intentionally includes overlapping applications/background.
- Verify D with Screen still excludes countdown and success flash, including a popup open at countdown completion. D with Camera image and I/Ctrl+C are unchanged.
- In a disposable Windows profile or after backing up settings, set nondefault window/flip/scaling/camera settings and Save OFF; close all windows and run `tCamView.exe -r`. Verify defaults, fresh save-policy epoch with saving ON, old camera mode/recovery records removed, unrelated files and diagnostic logs retained. New camera attempts may immediately create new recovery markers. Close normally, verify newly verified profiles and changed settings can be saved. Repeat with `--reset-settings` and `-r --debug`.
- Attempt `-r` while another viewer or capture worker is active; expect a clear refusal and unchanged saved data. Try two concurrent launches, including a reset launch, and confirm no partial startup settings are loaded. Verify menu Reset to Defaults still applies only next launch and suppresses stale commits. Test invalid command-line options and `--debug --log FILE` as before.

- Choose Preferences → Minimum opacity → 1%. Check Left Arrow and Opacity Control → 1% (alpha 1), right-click/drag, Up/Down and Right Arrow recovery. Confirm 0% is not offered, raising the minimum clamps the current opacity, and 10/20/30% behavior is unchanged. With Save ON, close at 1% in camera view and reopen; verify recovery via Right Arrow or `-r`. Reset must restore minimum 20% and opacity 100%.

## Viewer and capture behavior

- Preferences → Capture delay 3/5/10 seconds, default source Camera image. D copies the original pixels at negotiated capture size; Ctrl+C unchanged; S copies the visible screen area. Choose Screen, D, then paste into Paint/PowerPoint: actual client-area rectangle, no countdown or success flash. Repeat at different opacity, crop, picture-size modes, flips, and normal/ellipse/rounded/rectangle modes. Overlapping windows/background may appear in screen capture. Confirm switching source during an active countdown affects the *next* D only; close during countdown cancels it.
- In each borderless style, drag left/right/top/bottom and diagonal curved/straight boundary. Cursor should match direction; opposite edge/corner stays fixed. Shift maintains starting ratio (edge drag centers other axis). Interior moves, right-click menu works, P/M still proportional, N returns to normal, F toggles fullscreen. Verify minimum/maximum sizes, cross-monitor negative positions, higher DPI, opacity changes, drag cancellation, no visible resize border, no abnormal flicker. Test live video and clipboard still image. Check shape regions follow new size, no crop distortion beyond selected picture mode.
- Save ON: choose Screen in Primary, close/reopen, confirm selection. OFF: change source/window/mode, close/reopen, confirm previous values preserved. Reset restores Camera image next launch. Legacy settings lacking field default to Camera image.

## Display and fullscreen regression

- Test camera H, V and H+V flips at 160×120 and 640×480, at 1:1, enlargement and reduction, with Fast/Moderate/High and all picture size modes. Repeat with zoom/crop and window resizing. Check all four image edges for unintended black lines or clipped pixels (use a contrasting edge pattern if available). Verify I/Ctrl+C, S and clipboard preview remain unchanged.

- With camera Alt.Stretch, crop and both flips enabled, paste a nonsymmetric image. Clipboard entry starts in Stretch; all four picture modes work independently. Changing clipboard mode or pasting another image must not alter the camera mode. Copy with I/Ctrl+C or D (Camera image): original image, no camera flips or crop. Resume with Space: the retained still must remain unchanged until a camera frame arrives; camera mode, crop and flips then return. Verify the title includes `clipboard` only while a clipboard image is displayed, even when the modes match. Repeat paste during camera resume and with no camera connected.
- Compare Fast, Moderate and High with detailed images at 1:1, enlargement, reduction and mixed-axis scaling. Verify both camera and clipboard, all picture modes, immediate repaint, saved preference, OFF behavior and Moderate default after reset. Record CPU use on representative camera modes.
- With Always on Top enabled, overlap the taskbar deliberately and toggle F repeatedly from Normal Border and all three borderless shapes. Check restored geometry and final stacking; a brief shell transition can occur. Repeat in clipboard view, with opacity changes and across monitors. Verify Always on Top OFF remains OFF, switching away/minimizing/closing cancels pending reassertion, and no recurring topmost timer runs. Confirm exit from fullscreen saves pre-fullscreen layout.

## Regression

- All physical cameras and OBS; stable ID selection, resolution/FPS/format negotiation; Refresh Video Formats. Repeat switching, including two identical-name LifeCams. Copy/paste 24-bit DIB, odd-width images.
- 2–4 GUI instances, separate physical cameras, explicit OBS sharing, correct camera reservation. One instance's device reset must not target another. No stale worker after normal close; task manager normally shows GUI+capture worker per streaming window.
- Test actual BindToObject stall if it occurs: 4s warning, 10s RPC deadline, worker exit confirmed before targeted reset/reopen, UAC cancel, no duplicate worker/reset when old process still exiting. Bandwidth errors must not trigger reset. Verify sleep/wake and USB unplug/replug.
- With Save settings on exit enabled, verify mode saving from both primary and secondary instances after quick normal exit. Reverse the exit order and confirm that older observations cannot overwrite newer ones. Disabling Save settings on exit in the primary instance also affects already-open secondary instances. Verify that no new general settings or verified camera mode profiles are saved. Recovery markers may still be updated. Reset with secondary open: no stale settings written. Clipboard preview exit preserves general settings. Resume and save.
- Verify that DirectShow is the only active capture backend. Check the log header version, internal worker launch and PnP device reset. Record device IDs, exact mode and complete debug log for failures.

## UI and diagnostics

- Start normally, change camera/mode, close: routine status and save completion overlays absent; no extra 400ms confirmation delay. Manual failure remains actionable. Slow driver warning and UAC recovery remain visible. No log file created.
- Start with `--debug`; verify default log path and header, GUI and worker events, no console, no corrupt IPC, concurrent logs have distinct filenames. Test a new `--log` path, existing-file protection, invalid path fallback, log cap, normal close. Record frame rate and CPU usage for representative camera modes.
- Disconnect all cameras including virtual cameras, launch: placeholder/menu appears promptly after empty enumeration; clipboard paste works; attach a camera and rescan or wait for recovery. Test all cameras busy and a genuine enumeration failure. Confirm frozen frames after a failed connection are identified.
- Manual mode failure / bandwidth error: one concise notice in normal mode, detailed debug diagnostics. Automatic fallback success: no automatic bandwidth banner in normal mode. If all modes/cameras fail, a useful error remains.
- Compile `installer/tCamView.iss` in Inno Setup 6.3+ on Windows; check standard user install, desktop shortcut selected by default on first install, Start menu, upgrade with settings retained, rejection while any viewer runs. Verify uninstall with logs Yes/settings No, then logs No/settings Yes, then both Yes; only .log files in the default logs directory and the settings directory selected for deletion are removed. Verify that custom logs outside these deletion targets remain, and that custom logs stored inside the settings directory may be removed when settings deletion is selected. Use disposable test data. Silent uninstall preserves data. Test Korean/English UI. No signing certificate supplied.

## Camera modes and FPS evidence

- On LifeCam, C922, C270 and OBS, launch with --debug and inspect DS FPS LIST / DS FPS EVIDENCE. Compare menu per resolution/subtype with the native modes and discrete list. 24/25/29.97 must not appear from the range alone; genuine listed/native modes remain available.
- If IAMVideoControl is absent or returns an error/empty list, native modes remain selectable. Previously saved verified mode and modes verified in this session may be offered if a matching native capability still exists. No speculative FPS probes or new persistence schema.
- Try mode selection after refresh and reopen, including 30 vs 29.97; a changed capability index must not open a different mode. Verify rollback, profiles, and ordinary USB bandwidth errors.
- Measure startup time on representative cameras. The additional driver queries use the existing isolated worker deadline; hardware behavior is not established by compilation.

## v2.0.1 installer migration

- Build the supplied script with Inno Setup 6.3 or later (e.g., 7.1.1) on Windows, without SetupIconFile. Verify the application retains its webcam icon.
- Clean install: desktop shortcut initially checked; opt-out works. Upgrade an existing v2.x installation: prior task choice reused, same AppId and settings preserved. Check installed app entry and shortcuts.
- Existing known 1.3.7 MSI: approve removal, check exit code and product registration, then install. Test declined removal, MSI cancel, failure and required restart; setup must not copy new files in these cases. Test standard-user account with per-machine MSI, including UAC cancellation and manual fallback. Silent install with legacy MSI must stop without removing it. Other legacy ProductCodes are not auto-detected.
- Verify all user documents and license notices are installed and removed with the program. Test ZIP separately. See installer/INSTALLER_BUILD.md.

## Security and recovery checks

- Test Reset Camera Device on a supported USB camera in both an administrator account and a standard account with administrator credentials. Verify only the Windows system `pnputil.exe` is launched with elevation, never `tCamView.exe`; check the process image path and the specific target device. Verify cancel/deny, success, failure, slow UAC approval, the existing 60-second recovery deadline, and reconnect after the process exits. A Windows policy may suppress or change the UAC prompt. Test a second viewer using a different camera; the reserved target must not be reopened or reset concurrently.
- Try closing the viewer while a device restart is outstanding: it must refuse ordinary closure until completion and release its guard when the command exits. If forcibly terminated or during system shutdown, an already launched system command may continue independently; this is not a cancellable driver operation. Do not force termination during restart in ordinary use.
- Verify explicitly loaded system DLL image paths on Windows, including startup from a folder containing unrelated DLLs. Do not change process-wide DLL lookup policy for DirectShow filters. Run normal camera, virtual camera, clipboard and resize regression tests.
- Verify oversized/corrupt settings, camera profiles and save-policy files are rejected without an unbounded read. Do not test by altering a real user's settings; use disposable test data or a separate Windows profile.
- In a disposable Windows test profile, check that interactive uninstall refuses redirected tCamView data roots or a redirected logs directory. Use only dummy files in a temporary target folder; verify target files remain. Verify ordinary log/settings removal and MSI migration still work. This check is not a guarantee against concurrent reparse-point replacement.

## Release gate

Publish a build only after Windows hardware/GUI regression and packaging checks. Cross-compiled Windows test executable is not evidence of successful Windows runtime testing.
