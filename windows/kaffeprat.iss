; Kaffeprat installer (Inno Setup 6). SPDX-License-Identifier: AGPL-3.0-or-later
; Installs for the current user only, so no administrator password is needed.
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
DefaultDirName={localappdata}\Programs\Kaffeprat
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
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

[Run]
Filename: "{app}\Kaffeprat.exe"; Description: "Open Kaffeprat now"; Flags: nowait postinstall skipifsilent
; After an automatic update (a silent install), start Kaffeprat again the way it was: window or tray.
Filename: "{app}\Kaffeprat.exe"; Parameters: "--after-update={param:RELAUNCH|tray}"; Flags: nowait; Check: WizardSilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/IM Kaffeprat.exe /F"; Flags: runhidden; RunOnceId: "StopKaffeprat"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM llama-server.exe /F"; Flags: runhidden; RunOnceId: "StopEngine"
Filename: "{sys}\taskkill.exe"; Parameters: "/IM whisper-server.exe /F"; Flags: runhidden; RunOnceId: "StopWhisper"

[Messages]
FinishedLabel=Kaffeprat is installed. Your chats, accounts and models are kept in %LOCALAPPDATA%\Kaffeprat, so they stay safe when you update or uninstall.
