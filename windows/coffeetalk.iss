; CoffeeTalk installer (Inno Setup 6). SPDX-License-Identifier: AGPL-3.0-or-later
; Installs for the current user by default, so no administrator password is needed; people can
; choose "all users" (Program Files) instead, and pick the program folder, the folder where chats,
; accounts and models are kept (by default a "data" folder inside the program folder), and the
; folder for temporary files (downloads in progress, unpacking, updates). All three can be changed
; later in CoffeeTalk under Settings -> Folders. Updating never touches the data; uninstalling removes
; everything (see [UninstallRun] and CurUninstallStepChanged below).
; Silent installs can set the folders with /DIR="…" /DATADIR="…" /TEMPDIR="…".
; Built by GitHub Actions: iscc /DAppVersion=0.1.0 windows\coffeetalk.iss

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif

[Setup]
AppId={{8C1B2E5A-6F0D-4E7B-9C5E-2B1F0A9D7C31}
AppName=CoffeeTalk
AppVersion={#AppVersion}
AppVerName=CoffeeTalk {#AppVersion}
AppPublisher=CoffeeTalk contributors
AppPublisherURL=https://github.com/Kabifff/CoffeeTalk
AppSupportURL=https://github.com/Kabifff/CoffeeTalk/issues
AppUpdatesURL=https://github.com/Kabifff/CoffeeTalk/releases
; {autopf} is %LOCALAPPDATA%\Programs for "just me" and Program Files for "all users".
DefaultDirName={autopf}\CoffeeTalk
DisableDirPage=no
UsePreviousAppDir=yes
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
UsedUserAreasWarning=no
OutputDir=..\dist
OutputBaseFilename=CoffeeTalk-Setup-{#AppVersion}
SetupIconFile=..\assets\icons\coffeetalk.ico
UninstallDisplayIcon={app}\CoffeeTalk.exe
UninstallDisplayName=CoffeeTalk
LicenseFile=..\LICENSE
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
CloseApplications=force
RestartApplications=no

[Tasks]
Name: "desktopicon"; Description: "Put a CoffeeTalk icon on the desktop"
Name: "startup"; Description: "Start CoffeeTalk in the tray when I sign in (so my phone can always reach it)"; Flags: unchecked

[Files]
Source: "..\dist\win\CoffeeTalk.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\win\engine\*"; DestDir: "{app}\engine"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\dist\win\whisper\*"; DestDir: "{app}\whisper"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "..\THIRD_PARTY_NOTICES.md"; DestDir: "{app}"; Flags: ignoreversion

[Dirs]
; Data chosen inside Program Files (an all-users install): the people using CoffeeTalk need to write there.
Name: "{code:GetDataDir}"; Permissions: users-modify; Flags: uninsneveruninstall; Check: DataNeedsPermission
Name: "{code:GetTempDir}"; Permissions: users-modify; Flags: uninsneveruninstall; Check: TempNeedsPermission

[InstallDelete]
; Remove the previous engine so old files don't mix with the new ones.
Type: filesandordirs; Name: "{app}\engine"
Type: filesandordirs; Name: "{app}\whisper"
; CoffeeTalk used to be called Kaffeprat: updating from it replaces the old program and shortcuts.
Type: files; Name: "{app}\Kaffeprat.exe"
Type: files; Name: "{app}\Kaffeprat.exe.old"
Type: files; Name: "{autoprograms}\Kaffeprat.lnk"
Type: files; Name: "{autodesktop}\Kaffeprat.lnk"
Type: files; Name: "{userstartup}\Kaffeprat.lnk"

[Icons]
Name: "{autoprograms}\CoffeeTalk"; Filename: "{app}\CoffeeTalk.exe"
Name: "{autodesktop}\CoffeeTalk"; Filename: "{app}\CoffeeTalk.exe"; Tasks: desktopicon
Name: "{userstartup}\CoffeeTalk"; Filename: "{app}\CoffeeTalk.exe"; Parameters: "--tray"; Tasks: startup

[Registry]
; Where CoffeeTalk keeps its data and temporary files, if someone chose folders other than the
; usual ones. CoffeeTalk reads these when it starts; Settings -> Folders can change them later.
; Uninstalling removes the whole key.
Root: HKCU; Subkey: "Software\CoffeeTalk"; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\CoffeeTalk"; ValueType: string; ValueName: "DataDir"; ValueData: "{code:GetDataDir}"; Check: ShouldSaveDataDir
Root: HKCU; Subkey: "Software\CoffeeTalk"; ValueType: string; ValueName: "TempDir"; ValueData: "{code:GetTempDir}"; Check: ShouldSaveTempDir
Root: HKCU; Subkey: "Software\CoffeeTalk"; ValueType: none; ValueName: "TempDir"; Flags: deletevalue; Check: ShouldClearTempDir

[Run]
; Setup turns on Windows' RedirectionGuard for itself (Inno Setup 6.7 and newer), and programs it
; starts can inherit it, which stops uv's tool servers with error 448. Started as the original user,
; CoffeeTalk doesn't get it (or administrator rights) from an all-users install; otherwise it
; restarts itself from the desktop when it finds it on (cmd/coffeetalk/guard.go).
Filename: "{app}\CoffeeTalk.exe"; Description: "Open CoffeeTalk now"; Flags: nowait postinstall skipifsilent
; After an automatic update (a silent install), start CoffeeTalk again the way it was: window or tray.
Filename: "{app}\CoffeeTalk.exe"; Parameters: "--after-update={param:RELAUNCH|tray}"; Flags: nowait runasoriginaluser; Check: WizardSilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/IM CoffeeTalk.exe /F"; Flags: runhidden; RunOnceId: "StopCoffeeTalk"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM Kaffeprat.exe /F"; Flags: runhidden; RunOnceId: "StopOldName"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM llama-server.exe /F"; Flags: runhidden; RunOnceId: "StopEngine"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM whisper-server.exe /F"; Flags: runhidden; RunOnceId: "StopWhisper"
; Remove everything CoffeeTalk keeps on this computer: chats, accounts, settings, downloaded models,
; engines, temporary files, an old copy left by moving the data folder, the saved folder choices
; and firewall rules. Only CoffeeTalk's own files are deleted, never anything else in those folders,
; and never model files it only used from where they already were (from Ollama or your own).
Filename: "{app}\CoffeeTalk.exe"; Parameters: "uninstall-cleanup"; Flags: runhidden waituntilterminated; RunOnceId: "RemoveData"

[Messages]
FinishedLabel=CoffeeTalk is installed. Your chats, accounts and models are kept in their own folder, so they stay safe when you update. You can see or change all of CoffeeTalk's folders in its Settings, under Folders.
ConfirmUninstall=Are you sure you want to completely remove %1?%n%nThis also deletes everything CoffeeTalk keeps on this computer: your chats, accounts, settings and downloaded models. Model files you added yourself (from Ollama or your own folders) are left where they are.

[Code]
var
  DataPage, TempPage: TInputDirWizardPage;
  HasData: Boolean;
  // DataEdited is true once someone chooses their own data folder (or passes /DATADIR=); until
  // then it follows the program folder.
  DataEdited: Boolean;
  DataOffered: String;
  // TempEdited is true once someone chooses their own temporary files folder (or passes
  // /TEMPDIR=); until then it follows the data folder.
  TempEdited: Boolean;
  TempOffered: String;

// HasDB is true for a folder holding CoffeeTalk's database, under its name from before the
// rename (Kaffeprat) too.
function HasDB(Dir: String): Boolean;
begin
  Result := FileExists(AddBackslash(Dir) + 'coffeetalk.db') or FileExists(AddBackslash(Dir) + 'kaffeprat.db');
end;

// The usual data folder. A copy from before the rename keeps the folder it already has.
function StandardDataDir(): String;
begin
  Result := ExpandConstant('{localappdata}\CoffeeTalk');
  if not HasDB(Result) and HasDB(ExpandConstant('{localappdata}\Kaffeprat')) then
    Result := ExpandConstant('{localappdata}\Kaffeprat');
end;

// SavedValue reads a folder choice from the registry, where it was kept under the old name
// before the rename (CoffeeTalk moves it over when it next starts).
function SavedValue(Name: String; var V: String): Boolean;
begin
  Result := (RegQueryStringValue(HKCU, 'Software\CoffeeTalk', Name, V) and (V <> '')) or
    (RegQueryStringValue(HKCU, 'Software\Kaffeprat', Name, V) and (V <> ''));
end;

// Data from an earlier install: a folder chosen before, or data in the usual place.
function ExistingDataDir(): String;
var
  V: String;
begin
  Result := '';
  if SavedValue('DataDir', V) then
    Result := V
  else if HasDB(StandardDataDir()) then
    Result := StandardDataDir();
end;

// The usual temporary files folder: a "temp" folder inside the data folder, so big downloads
// finish on the same drive as the models.
function StandardTempDir(Data: String): String;
begin
  Result := AddBackslash(Data) + 'temp';
end;

function ExistingTempDir(): String;
var
  V: String;
begin
  Result := '';
  if SavedValue('TempDir', V) then
    Result := V;
end;

// The suggested data folder: a "data" folder inside the program folder. Installed for all users
// (in Program Files), it's the person's own AppData folder instead: Program Files is shared by
// everyone on the computer, and only administrators can write there.
function DefaultDataDir(): String;
begin
  if IsAdminInstallMode() then
    Result := StandardDataDir()
  else
    Result := AddBackslash(WizardDirValue()) + 'data';
end;

// The data folder CoffeeTalk will use: the existing one, or the one chosen on the page.
function ChosenDataDir(): String;
begin
  if HasData then
    Result := ExistingDataDir()
  else
    Result := DataPage.Values[0];
end;

procedure InitializeWizard();
begin
  HasData := ExistingDataDir() <> '';
  DataPage := CreateInputDirPage(wpSelectDir,
    'Where should CoffeeTalk keep your data?',
    'Chats, accounts, settings and downloaded AI models are kept here, on this computer. The phone and watch apps use them from here.',
    'The usual place is a "data" folder inside the program folder. Updating CoffeeTalk never touches it; uninstalling CoffeeTalk deletes it. ' +
    'Models can be several gigabytes each, so a roomy drive is a good choice. ' +
    'If the folder already holds other things, CoffeeTalk makes a "CoffeeTalk" folder inside it. ' +
    'You can move it later in CoffeeTalk''s Settings.' + #13#10#13#10 +
    'To continue, click Next. To choose another folder, click Browse.',
    False, 'CoffeeTalk data');
  DataPage.Add('');
  DataPage.Values[0] := ExpandConstant('{param:DATADIR|}');
  DataEdited := DataPage.Values[0] <> '';
  if not DataEdited then
    DataPage.Values[0] := StandardDataDir(); // replaced by the program folder's when the page shows
  DataOffered := DataPage.Values[0];

  TempPage := CreateInputDirPage(DataPage.ID,
    'Where should CoffeeTalk keep temporary files?',
    'Downloads in progress, files being unpacked and updates waiting to install go here.',
    'The usual place is a "temp" folder inside your data folder, so big model downloads finish on the same drive as your models. ' +
    'You can choose another folder, such as a fast drive with plenty of room. If it already holds other things, CoffeeTalk makes a ' +
    '"CoffeeTalk" folder inside it. You can change this later in CoffeeTalk''s Settings.' + #13#10#13#10 +
    'To continue, click Next. To choose another folder, click Browse.',
    False, 'CoffeeTalk temp');
  TempPage.Add('');
  TempEdited := ExpandConstant('{param:TEMPDIR|}') <> '';
  if TempEdited then
    TempPage.Values[0] := ExpandConstant('{param:TEMPDIR|}')
  else
    TempPage.Values[0] := StandardTempDir(ChosenDataDir());
  TempOffered := TempPage.Values[0];
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  // Updating or reinstalling: the folders stay where they are (they can be changed in Settings).
  Result := ((PageID = DataPage.ID) or (PageID = TempPage.ID)) and HasData;
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  // Until someone picks their own, the data folder follows the program folder.
  if (CurPageID = DataPage.ID) and not DataEdited then
  begin
    DataPage.Values[0] := DefaultDataDir();
    DataOffered := DataPage.Values[0];
  end;
  // Until someone picks their own, temporary files follow the data folder.
  if (CurPageID = TempPage.ID) and not TempEdited then
  begin
    TempPage.Values[0] := StandardTempDir(ChosenDataDir());
    TempOffered := TempPage.Values[0];
  end;
end;

function SameFolder(A, B: String): Boolean;
begin
  Result := CompareText(RemoveBackslashUnlessRoot(A), RemoveBackslashUnlessRoot(B)) = 0;
end;

function InsideFolder(Path, Dir: String): Boolean;
begin
  Result := Pos(Uppercase(AddBackslash(Dir)), Uppercase(AddBackslash(Path))) = 1;
end;

// InProgramParts is true for the program folder itself and the engine folders inside it, which
// every update replaces. Other folders inside the program folder, like "data", are left alone.
function InProgramParts(Dir: String): Boolean;
var
  App: String;
begin
  App := ExpandConstant('{app}');
  Result := SameFolder(Dir, App) or
    SameFolder(Dir, AddBackslash(App) + 'engine') or InsideFolder(Dir, AddBackslash(App) + 'engine') or
    SameFolder(Dir, AddBackslash(App) + 'whisper') or InsideFolder(Dir, AddBackslash(App) + 'whisper');
end;

function IsFullPath(Dir: String): Boolean;
begin
  Result := (Dir <> '') and ((Pos(':', Dir) > 0) or (Copy(Dir, 1, 2) = '\\'));
end;

// EmptyOrCoffeeTalkTemp is true for a folder that doesn't exist yet, is empty, or holds only
// CoffeeTalk's own temporary folders. CoffeeTalk makes a "CoffeeTalk" folder inside any other.
function EmptyOrCoffeeTalkTemp(Dir: String): Boolean;
var
  F: TFindRec;
  N: String;
begin
  Result := True;
  if FindFirst(AddBackslash(Dir) + '*', F) then
  try
    repeat
      N := Lowercase(F.Name);
      if (N <> '.') and (N <> '..') and (N <> 'tmp') and (N <> 'partial') and (N <> 'archives') and (N <> 'updates') then
      begin
        Result := False;
        Exit;
      end;
    until not FindNext(F);
  finally
    FindClose(F);
  end;
end;

// IsEmptyFolder is true for a folder that doesn't exist yet or has nothing in it.
function IsEmptyFolder(Dir: String): Boolean;
var
  F: TFindRec;
begin
  Result := True;
  if FindFirst(AddBackslash(Dir) + '*', F) then
  try
    repeat
      if (F.Name <> '.') and (F.Name <> '..') then
      begin
        Result := False;
        Exit;
      end;
    until not FindNext(F);
  finally
    FindClose(F);
  end;
end;

function CanWriteTo(Dir: String): Boolean;
var
  Test: String;
begin
  Result := False;
  if not ForceDirectories(Dir) then
    Exit;
  Test := AddBackslash(Dir) + '.coffeetalk-write-test';
  if SaveStringToFile(Test, 'ok', False) then
  begin
    DeleteFile(Test);
    Result := True;
  end;
end;

function NextButtonClick(CurPageID: Integer): Boolean;
var
  Dir, Data: String;
begin
  Result := True;
  if CurPageID = TempPage.ID then
  begin
    Dir := RemoveBackslashUnlessRoot(Trim(TempPage.Values[0]));
    Data := ChosenDataDir();
    if not IsFullPath(Dir) then
    begin
      MsgBox('Please choose a full folder path, like D:\CoffeeTalk temp.', mbError, MB_OK);
      Result := False;
      Exit;
    end;
    if SameFolder(Dir, Data) then
    begin
      MsgBox('Please choose a folder other than the data folder itself. A folder inside it, like ' + StandardTempDir(Data) + ', is fine.', mbError, MB_OK);
      Result := False;
      Exit;
    end;
    if not SameFolder(Dir, StandardTempDir(Data)) and not EmptyOrCoffeeTalkTemp(Dir) then
      Dir := AddBackslash(Dir) + 'CoffeeTalk';
    if SameFolder(Dir, Data) or InsideFolder(Data, Dir) then
      MsgBox('Your data folder can''t be inside the temporary files folder. Please choose another folder.', mbError, MB_OK)
    else if InProgramParts(Dir) then
      MsgBox('Please choose a folder other than the program folder and its engine folders, which updates replace. A folder like ' + StandardTempDir(Data) + ' is fine.', mbError, MB_OK)
    else if not EmptyOrCoffeeTalkTemp(Dir) then
      MsgBox(Dir + ' isn''t empty. Please choose an empty folder.', mbError, MB_OK)
    else if not CanWriteTo(Dir) then
      MsgBox('CoffeeTalk can''t write to ' + Dir + '.' + #13#10 + 'Please choose a folder you own, like one in your user folder or on another drive.', mbError, MB_OK)
    else
    begin
      if not SameFolder(Dir, TempOffered) then
        TempEdited := True;
      TempPage.Values[0] := Dir;
      TempOffered := Dir;
      Exit;
    end;
    Result := False;
    Exit;
  end;
  if CurPageID = DataPage.ID then
  begin
    Dir := RemoveBackslashUnlessRoot(Trim(DataPage.Values[0]));
    // A folder that already holds other things gets a CoffeeTalk folder of its own inside it,
    // unless it's CoffeeTalk data from before.
    if IsFullPath(Dir) and not IsEmptyFolder(Dir) and not HasDB(Dir) then
      Dir := AddBackslash(Dir) + 'CoffeeTalk';
    if not IsFullPath(Dir) then
    begin
      MsgBox('Please choose a full folder path, like D:\CoffeeTalk.', mbError, MB_OK);
      Result := False;
    end
    else if InProgramParts(Dir) then
    begin
      MsgBox('Please choose a folder other than the program folder and its engine folders, which updates replace. A folder inside it, like ' + AddBackslash(ExpandConstant('{app}')) + 'data, is fine.', mbError, MB_OK);
      Result := False;
    end
    else if not IsEmptyFolder(Dir) and not HasDB(Dir) then
    begin
      MsgBox(Dir + ' isn''t empty. Please choose an empty folder.', mbError, MB_OK);
      Result := False;
    end
    else if not CanWriteTo(Dir) then
    begin
      MsgBox('CoffeeTalk can''t write to ' + Dir + '.' + #13#10 + 'Please choose a folder you own, like one in your user folder or on another drive.', mbError, MB_OK);
      Result := False;
    end
    else
    begin
      if not SameFolder(Dir, DataOffered) then
        DataEdited := True;
      DataPage.Values[0] := RemoveBackslashUnlessRoot(Dir);
      DataOffered := DataPage.Values[0];
    end;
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

function GetTempDir(Param: String): String;
begin
  Result := RemoveBackslashUnlessRoot(TempPage.Values[0]);
end;

// All-users installs: a folder chosen inside Program Files gets write access for the people using it.
function DataNeedsPermission(): Boolean;
begin
  Result := IsAdminInstallMode() and (not HasData) and InsideFolder(DataPage.Values[0], ExpandConstant('{app}'));
end;

function TempNeedsPermission(): Boolean;
begin
  Result := IsAdminInstallMode() and (not HasData) and TempEdited and InsideFolder(TempPage.Values[0], ExpandConstant('{app}'));
end;

// Only a folder someone chose is saved; otherwise temporary files follow the data folder.
function ShouldSaveTempDir(): Boolean;
begin
  Result := TempEdited and (TempPage.Values[0] <> '') and not SameFolder(TempPage.Values[0], StandardTempDir(ChosenDataDir()));
end;

// A fresh install with the usual temporary files folder forgets one chosen for an earlier install.
function ShouldClearTempDir(): Boolean;
begin
  Result := (not HasData) and (not ShouldSaveTempDir()) and (ExistingTempDir() <> '');
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo, MemoTypeInfo, MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
var
  Data, Temp: String;
begin
  Data := ChosenDataDir();
  if HasData and (ExistingTempDir() <> '') and not TempEdited then
    Temp := ExistingTempDir()
  else if TempEdited then
    Temp := TempPage.Values[0]
  else
    Temp := StandardTempDir(Data);
  Result := MemoDirInfo + NewLine + NewLine + 'Your data (chats, accounts, models):' + NewLine + Space + Data +
    NewLine + NewLine + 'Temporary files (downloads in progress, unpacking, updates):' + NewLine + Space + Temp;
  if HasData then
    Result := Result + NewLine + NewLine + 'These stay where they are. You can change them in CoffeeTalk''s Settings, under Folders.';
  if MemoTasksInfo <> '' then
    Result := Result + NewLine + NewLine + MemoTasksInfo;
end;

// If CoffeeTalk was moved to a different program folder, tidy up the old one. Only CoffeeTalk's
// own files are removed, never anything else that happens to be there.
procedure CurStepChanged(CurStep: TSetupStep);
var
  Old: String;
begin
  // A quiet first install shows no pages: use the same suggestions the pages would have made.
  if (CurStep = ssInstall) and WizardSilent() and not HasData then
  begin
    if not DataEdited then
      DataPage.Values[0] := DefaultDataDir();
    if not TempEdited then
      TempPage.Values[0] := StandardTempDir(DataPage.Values[0]);
  end;
  if CurStep <> ssPostInstall then
    Exit;
  Old := WizardForm.PrevAppDir;
  if (Old = '') or SameFolder(Old, ExpandConstant('{app}')) or
    not (FileExists(AddBackslash(Old) + 'CoffeeTalk.exe') or FileExists(AddBackslash(Old) + 'Kaffeprat.exe')) then
    Exit;
  DeleteFile(AddBackslash(Old) + 'CoffeeTalk.exe');
  DeleteFile(AddBackslash(Old) + 'CoffeeTalk.exe.old');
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

// Uninstalling removes everything. CoffeeTalk itself deleted its data, temporary files and saved
// settings before its files were removed (see [UninstallRun]); this tidies what's left: its
// temporary folders if that didn't run, files updates leave in the program folder, the registry
// key, and the program folder itself once it's empty. Only CoffeeTalk's own files are deleted.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
var
  T, D, App: String;
begin
  if CurUninstallStep <> usPostUninstall then
    Exit;
  if not SavedValue('TempDir', T) then
  begin
    if not SavedValue('DataDir', D) then
      D := StandardDataDir();
    T := StandardTempDir(D);
  end;
  DelTree(AddBackslash(T) + 'tmp', True, True, True);
  DelTree(AddBackslash(T) + 'partial', True, True, True);
  DelTree(AddBackslash(T) + 'archives', True, True, True);
  DelTree(AddBackslash(T) + 'updates', True, True, True);
  RemoveDir(T);
  RegDeleteKeyIncludingSubkeys(HKCU, 'Software\CoffeeTalk');
  RegDeleteKeyIncludingSubkeys(HKCU, 'Software\Kaffeprat');
  App := ExpandConstant('{app}');
  DeleteFile(AddBackslash(App) + 'CoffeeTalk.exe.old');
  DeleteFile(AddBackslash(App) + 'Kaffeprat.exe');
  DeleteFile(AddBackslash(App) + 'Kaffeprat.exe.old');
  DelTree(AddBackslash(App) + 'engine', True, True, True);
  DelTree(AddBackslash(App) + 'whisper', True, True, True);
  RemoveDir(AddBackslash(App) + 'data');
  RemoveDir(ExpandConstant('{localappdata}\CoffeeTalk'));
  RemoveDir(ExpandConstant('{localappdata}\Kaffeprat'));
  RemoveDir(App);
end;
