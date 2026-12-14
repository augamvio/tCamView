# tCamView v2.0.1

**tCamView is a simple webcam viewer designed for educational use.** You can display your webcam video on top of the computer screen while teaching, presenting slides, demonstrating experiments or working with other applications.

[Download (GitHub Releases)](https://github.com/augamvio/tCamView/releases) · [한국어 안내](README_KO.md) · [Keyboard shortcuts](ShortCut.txt)

The following examples illustrate the main features of tCamView.

![tCamView feature example 1](https://github.com/augamvio/tCamView/raw/main/image1.jpg)  
![tCamView feature example 2](https://github.com/augamvio/tCamView/raw/main/image2.jpg)  
![tCamView feature example 3](https://github.com/augamvio/tCamView/raw/main/image3.jpg)  
![tCamView feature example 4](https://github.com/augamvio/tCamView/raw/main/image4.jpg)  

## How to use

Requires Windows 11 (x64). No additional runtime installation is required. Both webcam video and images copied to the clipboard can be displayed.

Choose **one** download:

- **ZIP (no installation):** Extract the entire ZIP to a folder and double-click `tCamView.exe`.
- **Installer:** Run `tCamView_2.0.1_Setup_x64.exe` and follow the instructions. A desktop shortcut is selected by default for new installations. You can also launch tCamView from the Start menu.

Close all running tCamView windows before installing or updating. If an earlier v1.x version is installed, uninstall it first.

1. Open tCamView and connect a webcam.
2. **Right-click the video window** to display the menu. Choose your camera under **Video Capture Devices**. If needed, choose a resolution and frame rate / format under **Video Resolutions**.
3. Drag the window to the desired position. Press **T** to toggle Always on Top; **E**, **R**, or **W** to change the window shape; **N** or **Esc** to return to a normal window.
4. Press **I** or **Ctrl+C** to copy the current image, then paste it into PowerPoint, Paint or another application. Press **S** to copy the visible screen area instead.
5. Press **G** or **Ctrl+V** to display an image from the clipboard in tCamView. For example, capture a screen area using **Win+Shift+S** and paste it into tCamView. Press **Space** to resume the camera preview.
6. Press **Q** to quit. For more shortcuts, see [ShortCut.txt](ShortCut.txt).

![tCamView menu](https://github.com/augamvio/tCamView/raw/main/image5.jpg)  

*v2.0.0: right-click menu and Window Styles submenu.*

## Features

The familiar controls from v1.3.7 remain available.

### 4 Picture Size Modes

- **Zoom [Z]:** Fit the video inside the window while preserving its aspect ratio. The entire image is visible.
- **Stretch [X]:** Fill the window, allowing the aspect ratio to change.
- **Center [C]:** Display the video without resizing; show its center if the window is smaller.
- **Alt.Stretch [A]:** Fill the window while preserving the aspect ratio; crop the excess area if necessary.

Picture size modes are managed independently for camera video and clipboard images. Stretch is the default mode when entering clipboard view. When a clipboard image is displayed, the window title includes `clipboard`.

### 5 Window Styles

- Normal Border [N or Esc]
- Borderless Ellipse [E]
- Borderless Rectangle [R]
- Rounded Rectangle [W]
- Full Screen [F] (toggle)

Drag the interior with the left mouse button to move the window (except full screen). Press **P/M** to increase/decrease the window size proportionally. In v2, you can also drag the edge of a borderless window to resize it; hold **Shift** to preserve the starting aspect ratio.

### Image Flipping and Opacity Control

- **H / V:** Horizontal / vertical flip of the camera video (toggle).
- **Up / Down Arrow:** Increase / decrease opacity.
- **Right / Left Arrow:** 100% opacity / minimum opacity (20% by default).
- **T:** Always on Top (toggle).

**Preferences → Minimum opacity** offers 1%, 10%, 20% or 30% (default: 20%). The 1% option is nearly invisible (alpha 1, about 0.4%). Press Right Arrow with the window focused to restore 100% opacity.

### Clipboard and Capture

| Shortcut | Action |
|---|---|
| I or Ctrl+C | Copy the current image (original image size, with flips applied only to camera images). |
| G or Ctrl+V | Display an image from the clipboard in the window. |
| Space | Resume the camera from clipboard view. |
| S | Copy the visible screen area. |
| D | Delayed capture (5 seconds by default). |

Use **Preferences → Capture delay** to select 3, 5 or 10 seconds, and **Preferences → Delayed capture source** to choose Camera image or Screen. Screen capture copies the actual rectangular screen area, so it may include the background outside a shaped window or overlapping windows. In contrast, camera image capture copies the webcam image at its original resolution, regardless of window shape or size, with image flipping applied.

### Crop / Window Size and Multiple Cameras

- **Page Up / Page Down:** Zoom in/out by cropping the camera image, without resizing the window.
- **P / M:** Increase/decrease the window size.
- **L / Q:** Minimize/quit.
- Launch tCamView again to display another camera in another window. Use different physical cameras; the available number depends on your cameras, drivers and USB bandwidth.

### Image Scaling Quality

Use **Preferences → Scaling quality** to select the image scaling quality.

- **Fast:** Prioritize processing speed.
- **Moderate (default):** High-quality downscaling.
- **High:** High-quality upscaling and downscaling.

## What's new in v2.0.1?

- Improved screen capture from the right-click menu to avoid menu fade-out artifacts.
- Renamed the screen capture menu item to match the documentation.
- Added a startup reset option (`-r` or `--reset-settings`).
- Added a near-transparent 1% minimum opacity option.
- Fixed black lines along the image edges when horizontal or vertical flipping is enabled.

## What's new in v2.0.0?

- Rebuilt as a single, self-contained Windows x64 application while keeping the familiar operation and keyboard shortcuts.
- Select supported camera resolutions, frame rates (FPS), and video formats (such as MJPG or YUY2).
- Resize borderless windows by dragging their edges with the mouse; hold Shift to preserve the aspect ratio.
- Independent picture size modes for camera video and clipboard images.
- Selectable image scaling quality (Fast, Moderate, or High).
- Choose the capture delay (3, 5, or 10 seconds) and capture source (camera image or screen).
- Save window size, position, and camera settings (resolution, FPS, video format, etc.), with an option to enable or disable automatic saving of settings.
- Improved multi-camera management and recovery when a camera or driver stops responding.

## Settings and troubleshooting

**Preferences → Save settings on exit** is enabled by default. The first (primary) window controls this shared option. When enabled, the primary saves general settings and each window saves its verified camera mode on normal exit. When disabled, previous settings still load but new user settings are not saved. Resume the camera before quitting to save changes made during clipboard view. **Reset to Defaults** in the primary window applies on next launch.

To reset settings and start with defaults, close all tCamView windows and run `tCamView.exe -r` (or `tCamView.exe --reset-settings`). Saved settings and camera mode/recovery records are reset, and Save settings on exit is enabled. Logs are kept. If reset is refused, close any remaining tCamView processes and try again.

If a camera is missing, use **Video Capture Devices → Rescan cameras**. If resolution choices are unavailable, try **Video Resolutions → Refresh Video Formats**. If a mode fails, try a different resolution, frame rate or format. USB bandwidth and driver limitations can cause even a listed mode to fail. Close other applications using the camera; try a different USB controller if using several cameras.

For persistent problems, **Video Capture Devices → Troubleshooting → Reconnect Camera** reopens the device. **Reset Camera Device...** (supported USB devices only) may request administrator approval. Recovery is not guaranteed for every driver failure.

To uninstall the installed version, go to Windows Settings → Apps → Installed apps → tCamView. You can choose whether to delete diagnostic logs and saved settings. To remove the ZIP version, simply delete the extracted files. Both versions share the same user settings.

## Technical notes

v2 uses Go, Win32 and DirectShow with an isolated capture worker. Seeing two tCamView processes per streaming window is normal.

Available frame rates (FPS) are based on supported and verified camera modes. Settings are stored under `%APPDATA%\tCamView`.

To collect a diagnostic log, run `tCamView.exe --debug`; logs are written under `%LOCALAPPDATA%\tCamView\logs` (up to 16 MiB per run).

## License and credits

Copyright © 2020–2026 Sung Deuk Kim. Published under GNU GPLv3; see [LICENSE.txt](LICENSE.txt) and [gpl-3.0.txt](gpl-3.0.txt). Go runtime/library notices: [GO-LICENSE.txt](GO-LICENSE.txt), [GO-PATENTS.txt](GO-PATENTS.txt). Complete corresponding source is supplied separately with each release.

The original v1.x used AForge.NET; v2 no longer uses those DLLs. Thanks to the AForge.NET developers, Go contributors, and Inno Setup developers.

tCamView v2 was developed and documented with the assistance of AI tools.

Project: https://github.com/augamvio/tCamView
