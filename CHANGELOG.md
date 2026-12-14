# Changelog

## 2.0.1 — Screen capture, startup reset, opacity and flip fix

- Defer screen capture from the popup menu until the menu has closed and the display has had time to settle; keep keyboard S responsive.
- Rename the menu item to Copy visible screen area.
- Add `-r` / `--reset-settings` for a fresh launch with default settings.
- Add a 1% minimum opacity option (alpha 1); keep the 20% default.
- Fix black lines along image edges when horizontal or vertical flipping is enabled.
- Keep the existing DirectShow capture, scaling quality and device-recovery policies.

## 2.0.0 — Major release

A new Windows x64 implementation of tCamView, retaining the familiar viewer functions and keyboard shortcuts of v1.3.7.

### Viewer and capture

- Single, self-contained executable built with Go and DirectShow; no separate application runtime required.
- Select camera resolution, frame rate and video format using driver-provided modes and verified fallback modes.
- Resize borderless windows using the mouse; hold Shift to preserve aspect ratio.
- Select delayed capture time (3/5/10 seconds) and source (camera image or screen).
- Independent picture size modes for camera video and clipboard images.
- Selectable image scaling quality (Fast, Moderate, or High).
- Improved fullscreen transitions and clipboard display handling.
- Improved multiple-camera management and recovery from camera failures.
- Remember window settings and the last verified mode per camera, with optional settings saving.
- Optional diagnostic logging and troubleshooting commands.

### Installation and documentation

- ZIP and installer distributions for Windows 11 x64.
- Desktop shortcut selected by default on new installations; existing v2.x task preferences are retained.
- The installer offers to remove the known v1.3.7 MSI with user consent. Existing v2.x settings are retained on updates.
- Optional removal of diagnostic logs and settings during interactive uninstall.
- English and Korean user guides and an English quick reference guide.
