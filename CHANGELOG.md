# Changelog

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
