; Kaffeprat installer (Inno Setup 6). SPDX-License-Identifier: AGPL-3.0-or-later
; Installs for the current user by default, so no administrator password is needed; people can
; choose "all users" (Program Files) instead, and pick both the program folder and the folder
; where chats, accounts and models are kept.
; Built by GitHub Actions: iscc /DAppVersion=0.1.0 windows\kaffeprat.iss

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif

[Setup]
AppId={{8C1B2E5A-6F0D-4E7B-9C5E-2B1F0A9D7C31}
AppName=Kaffeprat
AppVersion={#AppVersion}
AppVerName=Kaffeprat {#AppVersion}
AppPublisher=Kaffeprat contributors
AppPublisherURL=https://github.com/Kabifff/Kaffeprat
AppSupportURL=https://github.com/Kabifff/Kaffeprat/issues
AppUpdatesURL=https://github.com/Kabifff/Kaffeprat/releases
; {autopf} is %LOCALAPPDATA%\Programs for "just me" and Program Files for "all users".
DefaultDirName={autopf}\Kaffeprat
DisableDirPage=no
UsePreviousAppDir=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
UsedUserAreasWarning=no
OutputDir=..\dist
OutputBaseFilename=Kaffeprat-Setup-{#AppVersion}
SetupIconFile=..\assets\icons\kaffeprat.ico
UninstallDisplayIcon={app}\Kaffeprat.exe
UninstallDisplayName=Kaffeprat
LicenseFile=..\LICENSE
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=force
RestartApplications=no

[Tasks]
Name: "desktopicon"; Description: "Put a Kaffeprat icon on the desktop"
Name: "startup"; Description: "Start Kaffeprat in the tray when I sign in (so my phone can always reach it)"; Flags: unchecked

[Files]
Source: "..\dist\win\Kaffeprat.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\win\engine\*"; DestDir: "{app}\engine"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\dist\win\whisper\*"; DestDir: "{app}\whisper"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion

[InstallDelete]
; Remove the previous engine so old files don't mix with the new ones.
Type: filesandordirs; Name: "{app}\engine"
Type: filesandordirs; Name: "{app}\whisper"

[Icons]
Name: "{autoprograms}\Kaffeprat"; Filename: "{app}\Kaffeprat.exe"
Name: "{autodesktop}\Kaffeprat"; Filename: "{app}\Kaffeprat.exe"; Tasks: desktopicon
Name: "{userstartup}\Kaffeprat"; Filename: "{app}\Kaffeprat.exe"; Parameters: "--tray"; Tasks: startup

[Registry]
; Where Kaffeprat keeps its data, if someone chose a folder other than the usual one. Kaffeprat
; reads this when it starts; Settings -> "Where your data is kept" can change it later. It stays
; after uninstalling, like the data itself, so a reinstall finds everything again.
Root: HKCU; Subkey: "Software\Kaffeprat"; ValueType: string; ValueName: "DataDir"; ValueData: "{code:GetDataDir}"; Check: ShouldSaveDataDir

[Run]
Filename: "{app}\Kaffeprat.exe"; Description: "Open Kaffeprat now"; Flags: nowait postinstall skipifsilent
; After an automatic update (a silent install), start Kaffeprat again the way it was: window or tray.
Filename: "{app}\Kaffeprat.exe"; Parameters: "--after-update={param:RELAUNCH|tray}"; Flags: nowait; Check: WizardSilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/IM Kaffeprat.exe /F"; Flags: runhidden; RunOnceId: "StopKaffeprat"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM llama-server.exe /F"; Flags: runhidden; RunOnceId: "StopEngine"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM whisper-server.exe /F"; Flags: runhidden; RunOnceId: "StopWhisper"

[Messages]
FinishedLabel=Kaffeprat is installed. Your chats, accounts and models are kept in their own folder, so they stay safe when you update or uninstall. You can see or change that folder in Kaffeprat's Settings.

[Code]
var
  DataPage: TInputDirWizardPage;
  HasData: Boolean;

function StandardDataDir(): String;
begin
  Result := ExpandConstant('{localappdata}\Kaffeprat');
end;

// Data from an earlier install: a folder chosen before, or data in the usual place.
function ExistingDataDir(): String;
var
  V: String;
begin
  Result := '';
  if RegQueryStringValue(HKCU, 'Software\Kaffeprat', 'DataDir', V) and (V <> '') then
    Result := V
  else if FileExists(StandardDataDir() + '\kaffeprat.db') then
    Result := StandardDataDir();
end;

procedure InitializeWizard();
begin
  HasData := ExistingDataDir() <> '';
  DataPage := CreateInputDirPage(wpSelectDir,
    'Where should Kaffeprat keep your data?',
    'Chats, accounts, settings and downloaded AI models are kept here.',
    'Models can be several gigabytes each, so a roomy drive is a good choice. Kaffeprat needs to be able to write here. ' +
    'You can move it later in Kaffeprat''s Settings.' + #13#10#13#10 +
    'To continue, click Next. To choose another folder, click Browse.',
    False, 'Kaffeprat');
  DataPage.Add('');
  DataPage.Values[0] := StandardDataDir();
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  // Updating or reinstalling: the data stays where it is (it can be moved in Settings).
  Result := (PageID = DataPage.ID) and HasData;
end;

function SameFolder(A, B: String): Boolean;
begin
  Result := CompareText(RemoveBackslashUnlessRoot(A), RemoveBackslashUnlessRoot(B)) = 0;
end;

function CanWriteTo(Dir: String): Boolean;
var
  Test: String;
begin
  Result := False;
  if not ForceDirectories(Dir) then
    Exit;
  Test := AddBackslash(Dir) + '.kaffeprat-write-test';
  if SaveStringToFile(Test, 'ok', False) then
  begin
    DeleteFile(Test);
    Result := True;
  end;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Dir: String;
begin
  Result := True;
  if CurPageID = DataPage.ID then
  begin
    Dir := Trim(DataPage.Values[0]);
    if (Dir = '') or (Pos(':', Dir) = 0) and (Copy(Dir, 1, 2) <> '\\') then
    begin
      MsgBox('Please choose a full folder path, like D:\Kaffeprat.', mbError, MB_OK);
      Result := False;
    end
    else if SameFolder(Dir, ExpandConstant('{app}')) or (Pos(Uppercase(AddBackslash(ExpandConstant('{app}'))), Uppercase(AddBackslash(Dir))) = 1) then
    begin
      MsgBox('Please choose a folder outside the program folder, so updates and uninstalling never touch your data.', mbError, MB_OK);
      Result := False;
    end
    else if not CanWriteTo(Dir) then
    begin
      MsgBox('Kaffeprat can''t write to ' + Dir + '.' + #13#10 + 'Please choose a folder you own, like one in your user folder or on another drive.', mbError, MB_OK);
      Result := False;
    end
    else
      DataPage.Values[0] := RemoveBackslashUnlessRoot(Dir);
  end;
end;

function GetDataDir(Param: String): String;
begin
  Result := DataPage.Values[0];
end;

function ShouldSaveDataDir(): Boolean;
begin
  Result := (not HasData) and (not SameFolder(DataPage.Values[0], StandardDataDir()));
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo, MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
var
  Data: String;
begin
  if HasData then
    Data := ExistingDataDir()
  else
    Data := DataPage.Values[0];
  Result := MemoDirInfo + NewLine + NewLine + 'Your data (chats, accounts, models):' + NewLine + Space + Data;
  if MemoTasksInfo <> '' then
    Result := Result + NewLine + NewLine + MemoTasksInfo;
end;

// If Kaffeprat was moved to a different program folder, tidy up the old one. Only Kaffeprat's
// own files are removed, never anything else that happens to be there.
procedure CurStepChanged(CurStep: TSetupStep);
var
  Old: String;
begin
  if CurStep <> ssPostInstall then
    Exit;
  Old := WizardForm.PrevAppDir;
  if (Old = '') or SameFolder(Old, ExpandConstant('{app}')) or not FileExists(AddBackslash(Old) + 'Kaffeprat.exe') then
    Exit;
  DeleteFile(AddBackslash(Old) + 'Kaffeprat.exe');
  DeleteFile(AddBackslash(Old) + 'Kaffeprat.exe.old');
  DeleteFile(AddBackslash(Old) + 'LICENSE.txt');
  DeleteFile(AddBackslash(Old) + 'THIRD_PARTY_NOTICES.md');
  DeleteFile(AddBackslash(Old) + 'unins000.exe');
  DeleteFile(AddBackslash(Old) + 'unins000.dat');
  DelTree(AddBackslash(Old) + 'engine', True, True, True);
  DelTree(AddBackslash(Old) + 'whisper', True, True, True);
  RemoveDir(Old);
end;
