# tCamView v2.0.1 — Building the installer

Windows 11 x64 and Inno Setup 6.3 or later (e.g., 7.1.1) are required.

## Build instructions

Install Go 1.21 or later and Inno Setup 6.3 or later, then run `build.bat installer` from the source root. If automatic detection of ISCC fails, specify its actual path:

```cmd
set "ISCC=C:\Program Files\Inno Setup 7\ISCC.exe"
build.bat installer
```

Use `build.bat` to build the application executable. To package an already tested executable, open `installer/tCamView.iss` in the Inno Setup Compiler and select Compile (F9) without rebuilding the executable. The output is `dist/tCamView_2.0.1_Setup_x64.exe`. If rebuilding with a different Go version, verify that the license and patent notices match that version.

## Build the portable ZIP

After testing `tCamView.exe`, run `installer\make_portable_zip.bat` from the source root (or double-click it in the installer folder). It creates `dist/tCamView_2.0.1_Windows_x64.zip` without rebuilding the executable.

## Installation policy

- Per-user installation by default: `%LOCALAPPDATA%\Programs\tCamView`. UAC elevation is not required for a normal fresh installation.
- Retain the existing v2.x AppId. Updates preserve existing v2 settings and logs. Close all tCamView windows before installation.
- The desktop shortcut is selected by default for fresh installations. Existing v2 installations reuse the previous task selection. A Start menu shortcut is created; automatic startup is not configured.
- The installer uses the default Inno Setup icon (`SetupIconFile` is not specified). The embedded icon in `tCamView.exe` and `UninstallDisplayIcon` are retained.
- Only the known v1.3.7 MSI ProductCode `{10935923-7E0D-4F62-AF36-A45D9C05029E}` is eligible for automatic detection and removal. The installer checks the 32-bit and 64-bit HKLM/HKCU registry views and MSI product state. With user consent, it runs `msiexec /x <ProductCode> /norestart` immediately before installation. The new installation is aborted if removal is cancelled, fails, requires a restart, or cannot be confirmed. If necessary, remove the old version manually through Windows Settings. Unattended installation does not automatically remove the existing MSI. Other v1.x versions must be removed manually. If the new installation is cancelled or fails after MSI removal, v1.3.7 is not automatically restored. Settings from v1.x are not automatically migrated.
- Interactive uninstallation separately prompts to delete `.log` files in the default log directory (default: Yes) and settings/recovery records in `%APPDATA%\tCamView` (default: No). Unattended uninstallation preserves both. Custom logs outside the default log directory are not deleted.

## Pre-release verification

Compile and test the installer on Windows. Public source distributions do not include generated executables or separate code-signing certificates.

1. Fresh installation under a new Windows user account: verify the default desktop shortcut selection, Start menu shortcut, application launch, and uninstallation.
2. Installation of v2.0.1 over v1.3.7: test approval and cancellation of legacy removal, cancellation of elevation, aborting on MSI errors or restart requirements, fresh installation after successful removal, and the installed-apps list and shortcuts.
3. Update an existing v2.x installation: verify the matching AppId, preservation of the existing installation path and user settings/logs, reuse of the previous desktop shortcut selection, and a single entry in the installed-apps list.
4. Test all combinations of log/settings deletion and unattended uninstallation. Verify that the portable ZIP and installed versions share settings.
5. Test actual cameras, keyboard shortcuts, FPS, and multiple windows. See [TESTING.md](../docs/TESTING.md).

Attach the portable ZIP and compiled setup executable to the GitHub Release. GitHub generates the source archives from the release tag. Use the same application executable in the portable ZIP and installer.
