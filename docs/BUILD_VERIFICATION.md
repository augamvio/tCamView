# Build and release verification

Use this checklist for each release. Run the commands from the source directory on Windows x64 with Go 1.21 or newer.

## Build checks

```cmd
go version
build.bat test
build.bat
```

To inspect the executable's build information, run `go version -m tCamView.exe`. The release build uses `CGO_ENABLED=0`, Windows AMD64, `-trimpath` and `-ldflags="-H=windowsgui -s -w"`.

## Static analysis

```cmd
go vet ./...
```

The `unsafeptr` analyzer may report `possible misuse of unsafe.Pointer` warnings in the Win32 and DirectShow COM interoperability code, including conversions of native memory addresses to Go pointers. Review the warnings; they are not proof of a defect or of memory safety.

To run the remaining static analysis checks:

```cmd
go vet -unsafeptr=false ./...
```

Disabling the analyzer does not resolve the warnings or establish memory safety.

## Packaging checks

- Confirm the application version, embedded icon and matching documentation.
- Copy the Go LICENSE and PATENTS files from the toolchain used for the build (`go env GOROOT`) to `GO-LICENSE.txt` and `GO-PATENTS.txt`.
- Compile `installer/tCamView.iss` using Inno Setup (see `../installer/INSTALLER_BUILD.md`).
- Use the same tested executable in the portable ZIP and installer. If compiling the installer from an existing executable, use the compiler directly rather than rebuilding it.
- Verify the contents of the ZIP, installation and corresponding source package.

## Windows acceptance

Follow [TESTING.md](TESTING.md), including camera hardware, GUI, multiple instances, installation, upgrade and uninstall. Successful compilation alone is not evidence of successful Windows runtime or installer behavior. Record actual results and toolchain versions in private release records; do not mark unexecuted tests as passed.