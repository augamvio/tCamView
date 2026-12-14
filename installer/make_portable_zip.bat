@echo off
setlocal DisableDelayedExpansion
rem Package the already-built and tested tCamView.exe. No rebuild.
set "PACKAGE=tCamView_2.0.1_Windows_x64"
set "SOURCE_DIR=%~dp0.."
for %%I in ("%~dp0..\dist") do set "OUTPUT_DIR=%%~fI\"

powershell.exe -NoLogo -NoProfile -NonInteractive -Command "$ErrorActionPreference='Stop'; $src=[IO.Path]::GetFullPath($env:SOURCE_DIR); $name=$env:PACKAGE; $output=Join-Path $env:OUTPUT_DIR ($name+'.zip'); $files=@('tCamView.exe','README.md','README_KO.md','ShortCut.txt','LICENSE.txt','gpl-3.0.txt','GO-LICENSE.txt','GO-PATENTS.txt'); foreach($f in $files){if(-not [IO.File]::Exists((Join-Path $src $f))){throw ('Missing file: '+$f)}}; [void][IO.Directory]::CreateDirectory($env:OUTPUT_DIR); Add-Type -AssemblyName System.IO.Compression; Add-Type -AssemblyName System.IO.Compression.FileSystem; $temp=Join-Path $env:OUTPUT_DIR ([Guid]::NewGuid().ToString('N')+'.tmp'); try {$zip=[IO.Compression.ZipFile]::Open($temp,[IO.Compression.ZipArchiveMode]::Create); try {foreach($f in $files){[void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,(Join-Path $src $f),($name+'/'+$f),[IO.Compression.CompressionLevel]::Optimal)}} finally {$zip.Dispose()}; if([IO.File]::Exists($output)){[IO.File]::Replace($temp,$output,$null)}else{[IO.File]::Move($temp,$output)}} finally {if([IO.File]::Exists($temp)){[IO.File]::Delete($temp)}}"
if errorlevel 1 (
    echo Portable ZIP creation failed.
    exit /b 1
)
echo Portable ZIP created: "%OUTPUT_DIR%%PACKAGE%.zip"
exit /b 0
