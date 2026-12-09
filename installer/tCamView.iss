; Inno Setup 6.3 or later. Run build.bat installer from the source root.
#define AppName "tCamView"
#define AppVersion "2.0.0"
#define Publisher "Sung Deuk Kim"
[Setup]
AppId={{F9EB5B19-4536-4ABF-82B6-40F8F1F68811}
AppName={#AppName}
AppVersion={#AppVersion}
AppPublisher={#Publisher}
AppPublisherURL=https://github.com/augamvio/tCamView
DefaultDirName={localappdata}\Programs\tCamView
DefaultGroupName=tCamView
DisableProgramGroupPage=yes
UsePreviousTasks=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
MinVersion=10.0.22000
OutputDir=..\dist
OutputBaseFilename=tCamView_2.0.0_Setup_x64
; Default installer icon; tCamView.exe retains its embedded icon.
UninstallDisplayIcon={app}\tCamView.exe
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
VersionInfoVersion=2.0.0.0
VersionInfoProductVersion=2.0.0.0
CloseApplications=yes
RestartApplications=no
AppMutex=Local\tCamView_Active,Local\tCamView_Settings_Primary,Local\tCamView_Window_Slot_00,Local\tCamView_Window_Slot_01,Local\tCamView_Window_Slot_02,Local\tCamView_Window_Slot_03,Local\tCamView_Window_Slot_04,Local\tCamView_Window_Slot_05,Local\tCamView_Window_Slot_06,Local\tCamView_Window_Slot_07,Local\tCamView_Window_Slot_08,Local\tCamView_Window_Slot_09,Local\tCamView_Window_Slot_10,Local\tCamView_Window_Slot_11,Local\tCamView_Window_Slot_12,Local\tCamView_Window_Slot_13,Local\tCamView_Window_Slot_14,Local\tCamView_Window_Slot_15
[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
Name: "korean"; MessagesFile: "compiler:Languages\Korean.isl"
[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"
[Files]
Source: "..\tCamView.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\README_KO.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\ShortCut.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\GO-LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\GO-PATENTS.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\gpl-3.0.txt"; DestDir: "{app}"; Flags: ignoreversion
[Icons]
Name: "{autoprograms}\tCamView"; Filename: "{app}\tCamView.exe"; WorkingDir: "{app}"
Name: "{autodesktop}\tCamView"; Filename: "{app}\tCamView.exe"; WorkingDir: "{app}"; Tasks: desktopicon
[Run]
Filename: "{app}\tCamView.exe"; Description: "{cm:LaunchProgram,tCamView}"; Flags: nowait postinstall skipifsilent
[CustomMessages]
english.DeleteLogs=Delete tCamView diagnostic logs from the default logs folder?
korean.DeleteLogs=tCamView의 기본 로그 폴더에 저장된 진단 로그를 삭제하시겠습니까?
english.DeleteSettings=Also delete all saved tCamView settings and camera recovery records? Portable copies share these settings. Choose No to keep them.
korean.DeleteSettings=tCamView의 모든 사용자 설정과 카메라 복구 기록도 삭제하시겠습니까? 설치하지 않은 실행 파일도 이 설정을 공유합니다. 유지하려면 아니요를 선택하세요.
english.LogDeleteFailed=Some log files could not be removed. Close any viewer using them and delete them manually.
korean.LogDeleteFailed=일부 로그를 삭제하지 못했습니다. 사용 중인 프로그램을 종료하고 직접 삭제해 주세요.
english.SettingsDeleteFailed=Some settings could not be removed.
korean.SettingsDeleteFailed=일부 설정 파일을 삭제하지 못했습니다.
english.LegacyPrompt=tCamView 1.3.7 (MSI) is installed. Close all tCamView windows first. The old version must be removed before installing version 2.0.0. Remove it now? Administrator approval may be required.
korean.LegacyPrompt=tCamView 1.3.7(MSI)이 설치되어 있습니다. 모든 tCamView 창을 먼저 닫아 주세요. 2.0.0을 설치하기 전에 이전 버전을 제거해야 합니다. 지금 제거하시겠습니까? 관리자 승인이 필요할 수 있습니다.
english.LegacyManual=Please uninstall tCamView 1.3.7 in Windows Settings > Apps > Installed apps, then run this setup again.
korean.LegacyManual=Windows 설정 > 앱 > 설치된 앱에서 tCamView 1.3.7을 제거한 다음 이 설치 프로그램을 다시 실행해 주세요.
english.LegacyFailed=The previous version could not be removed (code %1).
korean.LegacyFailed=이전 버전을 제거하지 못했습니다(코드 %1).
english.LegacyRestart=Restart Windows to complete removal of the previous version, then run this setup again.
korean.LegacyRestart=이전 버전 제거를 완료하려면 Windows를 다시 시작한 다음 이 설치 프로그램을 다시 실행해 주세요.
[Code]
const
  LegacyProductCode = '{10935923-7E0D-4F62-AF36-A45D9C05029E}';
  LegacyUninstallKey = 'SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\{10935923-7E0D-4F62-AF36-A45D9C05029E}';

function MsiQueryProductState(ProductCode: String): Integer;
  external 'MsiQueryProductStateW@msi.dll stdcall';

function LegacyInstalled: Boolean;
var State: Integer;
begin
  State := MsiQueryProductState(LegacyProductCode);
  Log('Legacy MSI state: ' + IntToStr(State));
  // 5 = installed for current user; 1 = advertised. Check both registry views too.
  Result := (State = 5) or (State = 1) or
    RegKeyExists(HKLM32, LegacyUninstallKey) or
    RegKeyExists(HKLM64, LegacyUninstallKey) or
    RegKeyExists(HKCU32, LegacyUninstallKey) or
    RegKeyExists(HKCU64, LegacyUninstallKey);
end;

// Run after the user chooses Install, before copying new files.
// Never execute arbitrary registry UninstallString values or remove unknown products.
function PrepareToInstall(var NeedsRestart: Boolean): String;
var Code: Integer;
begin
  Result := '';
  if not LegacyInstalled then Exit;
  if WizardSilent then begin
    Result := CustomMessage('LegacyManual');
    Exit;
  end;
  if MsgBox(CustomMessage('LegacyPrompt'), mbConfirmation,
    MB_YESNO or MB_DEFBUTTON2) <> IDYES then begin
    Result := CustomMessage('LegacyManual');
    Exit;
  end;
  // The MSI service may request elevation for a per-machine installation.
  if not Exec(ExpandConstant('{sys}\msiexec.exe'),
    '/x ' + LegacyProductCode + ' /norestart', '', SW_SHOWNORMAL,
    ewWaitUntilTerminated, Code) then begin
    Result := FmtMessage(CustomMessage('LegacyFailed'), [IntToStr(Code)]) + #13#10 + CustomMessage('LegacyManual');
    Exit;
  end;
  Log('Legacy MSI removal exit code: ' + IntToStr(Code));
  if (Code = 3010) or (Code = 1641) then begin
    NeedsRestart := True;
    Result := CustomMessage('LegacyRestart');
    Exit;
  end;
  if ((Code = 0) or (Code = 1605)) and (not LegacyInstalled) then Exit;
  Result := FmtMessage(CustomMessage('LegacyFailed'), [IntToStr(Code)]) + #13#10 + CustomMessage('LegacyManual');
end;

// Refuse redirected app-specific data roots before wildcard deletion.
// DelTree itself does not recurse into reparse-point child directories.
function PlainDataDirectory(const Path: String): Boolean;
var Rec: TFindRec;
begin
  Result := False;
  if FindFirst(Path, Rec) then begin
    try
      Result := ((Rec.Attributes and FILE_ATTRIBUTE_DIRECTORY) <> 0) and
        ((Rec.Attributes and FILE_ATTRIBUTE_REPARSE_POINT) = 0);
    finally
      FindClose(Rec);
    end;
  end;
end;

// Delete only .log files within the dedicated default logs folder, never external paths.
// Settings and logs may also be used by portable copies; prompt separately.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var LogDir, SettingsDir: String;
begin
  if (CurUninstallStep <> usPostUninstall) or UninstallSilent then Exit;
  LogDir := ExpandConstant('{localappdata}\tCamView\logs');
  SettingsDir := ExpandConstant('{userappdata}\tCamView');
  if DirExists(LogDir) then begin
    if MsgBox(CustomMessage('DeleteLogs') + #13#10 + LogDir, mbConfirmation, MB_YESNO or MB_DEFBUTTON1) = IDYES then begin
      if PlainDataDirectory(ExpandConstant('{localappdata}\tCamView')) and PlainDataDirectory(LogDir) then begin
        if not DelTree(LogDir + '\*.log', False, True, False) then
          MsgBox(CustomMessage('LogDeleteFailed'), mbInformation, MB_OK);
        RemoveDir(LogDir);
        RemoveDir(ExpandConstant('{localappdata}\tCamView'));
      end else
        MsgBox(CustomMessage('LogDeleteFailed'), mbInformation, MB_OK);
    end;
  end;
  if DirExists(SettingsDir) then begin
    if MsgBox(CustomMessage('DeleteSettings') + #13#10 + SettingsDir, mbConfirmation, MB_YESNO or MB_DEFBUTTON2) = IDYES then begin
      if PlainDataDirectory(SettingsDir) then begin
        if not DelTree(SettingsDir, True, True, True) then
          MsgBox(CustomMessage('SettingsDeleteFailed'), mbInformation, MB_OK);
      end else
        MsgBox(CustomMessage('SettingsDeleteFailed'), mbInformation, MB_OK);
    end;
  end;
end;
