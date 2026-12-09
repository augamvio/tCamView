@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>nul || (echo Go 1.21 or newer is required. & exit /b 1)
if /i "%~1"=="test" goto test
if /i "%~1"=="icon" goto icon
if /i "%~1"=="installer" goto installer
if not "%~1"=="" (echo Usage: build.bat [test ^| icon ^| installer] & exit /b 1)
:build
set CGO_ENABLED=0
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags="-H=windowsgui -s -w" -o tCamView.exe . || exit /b 1
echo Build complete: tCamView 2.0.0
exit /b 0
:test
go test ./... || exit /b 1
exit /b 0
:icon
go run ./assets/iconres assets/webcam.ico icon_windows_amd64.syso || exit /b 1
exit /b 0
:installer
call "%~f0" || exit /b 1
if not defined ISCC (
  where ISCC.exe >nul 2>nul && set "ISCC=ISCC.exe"
)
if not defined ISCC if exist "%LOCALAPPDATA%\Programs\Inno Setup 7\ISCC.exe" set "ISCC=%LOCALAPPDATA%\Programs\Inno Setup 7\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles%\Inno Setup 7\ISCC.exe" set "ISCC=%ProgramFiles%\Inno Setup 7\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles(x86)%\Inno Setup 7\ISCC.exe" set "ISCC=%ProgramFiles(x86)%\Inno Setup 7\ISCC.exe"
if not defined ISCC if exist "%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe" set "ISCC=%LOCALAPPDATA%\Programs\Inno Setup 6\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe" set "ISCC=%ProgramFiles(x86)%\Inno Setup 6\ISCC.exe"
if not defined ISCC if exist "%ProgramFiles%\Inno Setup 6\ISCC.exe" set "ISCC=%ProgramFiles%\Inno Setup 6\ISCC.exe"
if not defined ISCC (echo Inno Setup 6.3+ required. Set ISCC to the full path of ISCC.exe. & exit /b 1)
"%ISCC%" "installer\tCamView.iss" || exit /b 1
exit /b 0
