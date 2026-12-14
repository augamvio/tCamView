# tCamView v2.0.1 — Developer guide

This guide is a map of the source and the design constraints that should survive future changes. User controls are described in [README.md](../README.md) and [ShortCut.txt](../ShortCut.txt). Use [DEBUG_GUIDE.md](DEBUG_GUIDE.md), [TESTING.md](TESTING.md) and [BUILD_VERIFICATION.md](BUILD_VERIFICATION.md) for diagnostics, regression tests and release checks.

## 1. Build and first steps

The target is Windows 11 x64. The application is written in Go (module requires Go 1.21 or newer), using the standard library, Win32 and DirectShow. No external Go module or separately installed application runtime is required. Build from the source root:

```cmd
build.bat
```

`build.bat test` runs the automated tests and is recommended after source code changes and before release.

`build.bat icon` regenerates `icon_windows_amd64.syso` from `assets/webcam.ico` using `assets/iconres/main.go`. The resource is already supplied.

`build.bat installer` builds the executable and invokes Inno Setup 6.3+; see [installer instructions](../installer/INSTALLER_BUILD.md). If the executable has already passed acceptance tests, compile the installer directly to avoid replacing it with a new build.

Most files are in package `main`. Windows-specific files use Windows build constraints or the `_windows.go` suffix. The platform-independent policy/geometry tests also run on other operating systems. Keep `*_test.go` files; they are not linked into the ordinary executable.

## 2. Architecture and source map

```mermaid
flowchart TD
    UI[GUI process: Win32 message loop] --> CM[Camera management goroutine]
    UI --> CL[Clipboard / window / settings]
    CM -->|gob requests and replies via pipes| CW[Isolated capture worker process]
    CW --> DS[DirectShow graph and camera]
    CW -->|mapped frame buffer| CM
    CM --> FB[Displayed frame buffer]
    CL --> FB
    FB --> GDI[GDI rendering on GUI thread]
```

Both processes use the same executable. `main()` in `main_windows.go` dispatches the internal `--capture-worker` mode before normal GUI startup. A streaming viewer usually has one GUI process and one capture worker. Enumeration may also create a temporary worker. The capture worker is not a separate application to distribute.

Read these files in this order when first approaching the project:

| Area | Files | Entry points / responsibilities |
|---|---|---|
| Startup and dispatch | `main_windows.go`, `launch_windows.go` | `main`, `wndProc`, startup, GUI thread, frame publication and shutdown |
| Window and commands | `ui_windows.go`, `borderless_resize*.go`, `window_restore_geometry.go`, `window_cascade.go` | `onMenu`, `onKey`, `changeWindowMode`, shape regions and sizing |
| Camera orchestration | `camera_windows.go`, `camera_*policy.go`, `camera_selection.go`, `camera_cooldown.go`, `recovery_policy.go` | `cameraWorker`, commands, connection state, switching and recovery |
| Process isolation | `capture_ipc_windows.go` | `startCaptureProcess`, `call`, `captureChild`, frame mapping and lifetime |
| DirectShow | `directshow_windows.go`, `directshow_graph_windows.go`, `directshow_caps_windows.go`, `directshow_callback_windows.go`, `directshow_clock_windows.go` | Enumeration, graph negotiation, media types, frame callbacks and timing |
| Modes and identity | `camera_formats.go`, `camera_menu_modes.go`, `ds_mode_rates.go`, `camera_identity.go`, `camera_reservation*.go` | Driver evidence, stable device identity, menus and reservations |
| Frame conversion | `directshow_yuv.go`, `directshow_frame_health.go`, `frame_stability.go` | Pixel conversion, frame health and verification |
| Display | `render_windows.go`, `render_geometry.go`, `display_policy.go`, `scaling_quality.go` | `drawFrame`, source/destination rectangles, scaling, crop and flips |
| Clipboard and capture | `clipboard_windows.go`, `clipboard_dib.go`, `delayed_capture.go` | `pasteClipboard`, `imageForClipboardCopy`, screen capture, countdown policy |
| Settings | `settings.go`, `settings_windows.go`, `settings_persistence.go`, `save_policy*.go`, `camera_mode_profiles.go` | Schema, primary ownership, shared save policy, verified per-camera modes |
| System and diagnostics | `device_reset_windows.go`, `system_dll_windows.go`, `bounded_file.go`, `debug_options.go`, `directshow_diagnostics_windows.go` | Targeted restart, DLL paths, bounded reads and logs |

The GUI thread owns HWND operations and rendering. Camera commands are submitted to the camera management goroutine; device/format/status changes are posted back to the GUI. `app.frameMu` protects the displayed frame, its dimensions and source; `requestPaint` coalesces paint requests. Preserve this thread boundary and avoid blocking the GUI message loop on driver operations.

## 3. Camera capture and recovery

### Isolation and device identity

DirectShow is the only active camera backend. The earlier dual-backend design was retired during development; do not reintroduce Media Foundation implicitly as a fallback. Some shared media-type names and compatibility fields remain intentionally.

`capture_ipc_windows.go` starts the same executable by its absolute path, uses gob messages over inherited pipes, and transfers frame data through a named memory mapping. The worker is attached to a job object. A stalled driver call should not indefinitely block the GUI: the existing slow-operation warning and RPC deadline are approximately 4 and 10 seconds for the relevant calls. Termination and reset guards prevent reopening a device while an old capture/reset is still outstanding. Do not replace this with an unbounded synchronous DirectShow call on the GUI thread.

Prefer the device's stable identity, not its friendly name or enumeration order. Two cameras can have identical names. The reservation name is derived from the backend and device identity. Automatic selection excludes cameras reserved by another viewer; explicit OBS sharing is a deliberate exception. Preserve device identity across rescan and mode refresh.

### Mode selection and verification

`dsEnumerateModes`, `dsEvidenceModes` and the mode-menu helpers derive choices from native capabilities and discrete frame intervals supplied by the driver. When discrete-rate evidence is unavailable, eligible previously verified modes may supplement the native entries for the same device, dimensions and subtype. A reported min/max FPS range alone does not establish every intermediate rate. Distinguish 29.97 and 30 FPS; do not infer a mode solely from the menu position or an old native index.

The camera manager prefers MJPG where appropriate, negotiates a mode, verifies actual frames, and handles rollback/fallback. Save only verified observations, not a requested but failed trial. A saved mode does not guarantee future availability; USB bandwidth, device drivers and other applications can change the outcome.

### Recovery and security

Reconnect closes and reopens the capture path. Reset Camera Device is a targeted supported-USB operation, not a general response to all connection failures. Ordinary bandwidth errors must not trigger a device reset. Preserve the reservation and pending-operation guards and the cooldown/recovery policy. A driver restart may fail or outlive a forcibly terminated viewer.

The only elevated executable used for device restart is the system `pnputil.exe`, resolved via the Windows system directory and invoked with a validated device instance ID. Do not elevate the GUI executable or invoke a shell for this operation. Maintain the explicit system DLL paths, bounded configuration reads and installer deletion safeguards. A successful compile cannot establish real driver behavior or eliminate all security risks.

## 4. Rendering and clipboard processing

Camera video and clipboard images share a display path but not all display state. `app.clipboardView` indicates the requested capture pause/resume state; `app.frameIsClipboard` identifies the actual displayed buffer under `frameMu`. On Space, the still image can remain until a camera frame arrives. Do not substitute the request flag for the actual frame source in painting, title updates or image copying.

`setStillFrame` starts a new clipboard session in Stretch; subsequent pastes during that session keep its selected mode. The camera mode remains independent. `pictureModeForFrame` and `displayPolicy` select the displayed mode and suppress crop and flips for clipboard frames. `windowCaption` and `updateWindowTitle` use the same source distinction. Camera frame publication restores camera display policy, including the camera title.

The GDI renderer computes source and destination geometry before applying scaling quality. `useHalftone` selects:

| Preference | Scaling behavior |
|---|---|
| Fast | COLORONCOLOR |
| Moderate (default) | HALFTONE when either axis shrinks |
| High | HALFTONE whenever either axis changes size |

The renderer sets the brush origin when HALFTONE is selected and retains a fallback path. A 1:1 operation does not need scaling. Test performance and quality on real streams, not only still images; the setting affects both camera and clipboard display.

I/Ctrl+C and D with Camera image copy original-size image data, applying camera flips only for a camera frame. They do not capture the resized or cropped window. S and D with Screen copy the rectangular on-screen area, including overlapping content or the background outside a shaped region. The delayed screen path clears countdown/flash effects before capture. Keyboard S captures directly when no popup is active or settling. Popup commands schedule capture after TrackPopupMenu returns and DestroyMenu runs; the GUI timer waits at least 500 ms, and postpones capture while a reopened popup is active or settling. The delayed-screen path retains its 250 ms settling interval. Timer deadlines are checked again on delivery, including stale timer messages; timer failure reports an error rather than capturing immediately. The settling interval is not a guarantee that every Windows animation has completed. Preserve these distinctions if changing menu labels or capture logic.

## 5. Window management

The normal window uses `WS_OVERLAPPEDWINDOW`; borderless styles and fullscreen use `WS_POPUP`. Ellipse and rounded rectangle use GDI regions. `changeWindowMode` preserves the visible video area on ordinary style changes, records the previous outer rectangle/style before fullscreen, and removes the old shape region before the transition. `applyRegion` restores the intended shape. Borderless mouse resizing has explicit hit testing and Shift aspect-ratio behavior.

When exiting fullscreen with Always on Top enabled, the shell can reorder the taskbar. Restore the requested stacking immediately, then schedule a single GUI-thread `WM_TIMER` with a 10 ms interval. The deferred action clears and reasserts topmost without moving, resizing or activating the window. Keep the checks for current mode, topmost preference, unchanged bounds, foreground, visibility, minimization, closing and expiry. Do not add a permanent watchdog or manipulate the taskbar. The timer interval is a scheduling request, not a guaranteed completion time.

When saving settings in fullscreen, use the pre-fullscreen layout converted from outer HWND geometry to client geometry. A temporary fullscreen session should not become the next startup layout. Current region-based curved edges are binary masks; image scaling quality does not antialias the outer window boundary.

## 6. Settings and multiple instances

Windows data root: `%APPDATA%\tCamView` (shared by ZIP and installed versions).

| Data | Responsibility |
|---|---|
| `settings.json` | Primary viewer's general settings, preferred device and layout |
| `save-policy.json` | Shared save-on-exit option and reset epoch |
| `camera-modes/` | Verified mode profiles and recovery markers keyed by device identity |

The primary instance owns general settings; secondary instances must not overwrite them. Each viewer can commit its own verified camera modes at normal exit if the shared policy and epoch allow it. OFF loads previous settings but prevents new user-setting commits. Recovery markers may still be written while saving is disabled. Reset invalidates old sessions by changing `reset_epoch`; stale windows cannot write old settings back. Do not write general settings on exit in clipboard preview; resume the camera to save them. Startup `-r` / `--reset-settings` requires no other tCamView process in the same Windows session and primary ownership. It shares the reset implementation and save-policy mutex, but does not suppress new-session profile writes or on-exit saves. The startup settings/policy snapshot uses the same lock; a lock failure aborts startup rather than reading a partially reset state. Normal debug logs are not deleted. Keep older compatible JSON layouts readable and default absent `scaling_quality` to Moderate.

Opacity is stored as alpha (1–255), with the minimum stored as a percentage (1/10/20/30; default 20). `opacity.go` shares the conversion and clamp between UI and settings. The 1% preset maps to alpha 1 (~0.4%); other presets keep the original conversion. Saved alpha 1 is restored when allowed by the minimum. Reset restores 100% opacity.

`withSavePolicyLock` serializes policy changes, resets and commits with `Local\tCamView_SavePolicy`. Keep this name stable in future releases sharing these files. Close all GUI and worker processes before replacing the executable. Also preserve the primary, camera and window-slot identifiers unless a deliberate compatibility change is designed.

## 7. Diagnostics, tests and release

Normal execution does not create a diagnostic log. `--debug` enables bounded logging (16 MiB per launch) and `--log` selects a new custom path in debug mode. The worker's stdout is reserved for the gob protocol, not text logging. See [DEBUG_GUIDE.md](DEBUG_GUIDE.md). Review log device paths and identifiers before sharing.

Start with `build.bat test`, then run the Windows acceptance list. Pay special attention to multiple identical-name cameras, USB bandwidth, hardware reset, save/reset policy, clipboard source transitions, scaling, and fullscreen/taskbar behavior. The platform-independent tests, Windows test compilation and hardware acceptance are separate checks.

Release exactly one tested Windows x64 executable in the portable ZIP and installer, with corresponding source separately available. Keep the Go runtime notices aligned with the actual release toolchain, and retain GPLv3 notices. Source distributions include all source and tests, build resources, installer script and documentation, but not generated executables, diagnostic logs or personal settings. See [BUILD_VERIFICATION.md](BUILD_VERIFICATION.md).

## 8. Known limits and future changes

- Driver capabilities and USB bandwidth limit simultaneous cameras and successful modes. Device restart is not guaranteed to recover every driver.
- The current GDI/region approach favors simple, stable window behavior. True per-pixel edge antialiasing would require a different compositing path and regression tests for opacity, capture, sizing and fullscreen; it is not part of v2.0.1.
- Preserve the behavior described above when refactoring. Keep a private development record of hardware observations and unsuccessful approaches, separate from public documentation. Change one subsystem at a time and rerun the relevant tests.
