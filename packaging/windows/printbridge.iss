; Windows installer for the ZenShop print bridge (Inno Setup 6).
;   ISCC /DAppVersion=1.2.0 /DArch=x64 /DSourceExe=C:\path\printbridge-windows-amd64.exe /OC:\path\dist printbridge.iss
; Arch: x64 or arm64. Installs per user by default (no administrator rights), starts the bridge at the
; end; the bridge then adds itself to the login items (Run key), which the uninstaller removes.

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef Arch
  #define Arch "x64"
#endif
#ifndef SourceExe
  #error Pass /DSourceExe=<path of printbridge.exe>
#endif

#define AppName "ZenShop Print Bridge"
#define ExeName "printbridge.exe"

[Setup]
AppId={{83017290-5B65-4C94-A89B-E9C5CFE46281}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher=ZenShop
DefaultDirName={autopf}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
#if Arch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
OutputBaseFilename=ZenShopPrintBridge-{#AppVersion}-windows-{#Arch}-setup
SetupIconFile=..\..\bridge\assets\icon.ico
UninstallDisplayIcon={app}\{#ExeName}
UninstallDisplayName={#AppName}
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
; Upgrades: close the running bridge (Restart Manager) before replacing it.
CloseApplications=force
RestartApplications=no

[Languages]
Name: "italian"; MessagesFile: "compiler:Languages\Italian.isl"
Name: "english"; MessagesFile: "compiler:Default.isl"

[Files]
Source: "{#SourceExe}"; DestDir: "{app}"; DestName: "{#ExeName}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#AppName}"; Filename: "{app}\{#ExeName}"

[Run]
Filename: "{app}\{#ExeName}"; Description: "{cm:LaunchProgram,{#AppName}}"; Flags: nowait postinstall

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM {#ExeName}"; Flags: runhidden; RunOnceId: "StopBridge"

[Code]
// The bridge registers itself in HKCU\...\Run on first start: remove that entry on uninstall.
procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
    RegDeleteValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'ZenShopPrintBridge');
end;
