# Debug guide — v2.0.0

The same GUI executable is used for normal and diagnostic launches. No console-mode executable is needed.

```cmd
tCamView.exe --debug
tCamView.exe --debug --log "C:\Temp\new-debug.log"
```

By default, logs are under `%LOCALAPPDATA%\tCamView\logs` with time and process ID in the filename. Custom log directories must already exist; existing files are never overwritten. Each launch has a 16 MiB limit; subsequent diagnostics are discarded rather than expanding the file. If opening a log fails, a notice is shown and execution continues. The child writes diagnostics to stderr relayed by the parent; the gob control protocol remains on stdout. Do not redirect stdout for diagnostic logging. Normal execution creates no diagnostic file.

Useful events: WORKER START/EXIT/TIMEOUT, DS BindToObject BEGIN/END, DS CAPS PROBE, DS FPS LIST (HRESULT/count), DS FPS EVIDENCE (returned intervals and menu count), FORMATS REFRESH OK/FAILED, DS ACTIVE, PROFILE VERIFIED (in memory), PROFILE SAVED (on close), PROFILE SAVE SKIPPED/FAILED, DEVICE RESET REQUEST/OK, DRIVER WAIT. Review device paths and local identifiers before public sharing. Exit other viewer instances before testing unless testing multiple windows. UAC is used only for targeted USB device restart. The interactive uninstaller may remove .log files in the default logs directory and, separately, the settings directory (`%APPDATA%\tCamView`). Custom logs inside either deletion target may also be removed; logs outside these targets are not targeted by this optional data cleanup. Copy logs before uninstall if needed.
