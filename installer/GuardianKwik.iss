; Inno Setup script for Guardian and Kwik (Drexx Technologies).
;
; Requires Inno Setup 6.3 or newer (https://jrsoftware.org/isinfo.php).
; Do not compile this file directly. Run build.ps1 (Windows) or build.sh first:
; they cross-compile the programs into payload\ and generate the wizard text.
;
; Compile from the command line with:
;   ISCC.exe /DMyAppVersion=0.3.0 GuardianKwik.iss

#ifndef MyAppVersion
  #define MyAppVersion "0.3.0"
#endif
; The Windows file-version field must be numeric, so a pre-release such as
; 1.0.7-beta.1 uses 1.0.7 there. The full text stays in the wizard and file name.
#ifndef MyAppVersionInfo
  #if Pos("-", MyAppVersion) > 0
    #define MyAppVersionInfo Copy(MyAppVersion, 1, Pos("-", MyAppVersion) - 1)
  #else
    #define MyAppVersionInfo MyAppVersion
  #endif
#endif
#define MyAppName "Guardian and Kwik"
#define MyPublisher "Drexx Technologies"

[Setup]
AppId={{CC218229-CCD9-46F3-A9F3-A7B5C13F1DCE}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} {#MyAppVersion}
AppPublisher={#MyPublisher}
DefaultDirName={autopf}\Drexx Technologies\Guardian and Kwik
DefaultGroupName=Drexx Technologies
DisableProgramGroupPage=yes
OutputDir=output
OutputBaseFilename=GuardianKwik-Setup-{#MyAppVersion}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
; Installs for all users when run as administrator. The user can also choose
; "Install for me only" in the dialog, which needs no administrator rights.
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog
ArchitecturesAllowed=x64compatible or arm64
ArchitecturesInstallIn64BitMode=x64compatible or arm64
ChangesEnvironment=yes
UninstallDisplayName={#MyAppName}
VersionInfoVersion={#MyAppVersionInfo}
VersionInfoCompany={#MyPublisher}
VersionInfoDescription={#MyAppName} Setup

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Types]
Name: "full"; Description: "Guardian and Kwik (recommended)"
Name: "guardianonly"; Description: "Guardian only"
Name: "kwikonly"; Description: "Kwik only"
Name: "custom"; Description: "Custom installation"; Flags: iscustom

[Components]
Name: "guardian"; Description: "Guardian: snapshot, version and restore your projects (gdrn command)"; Types: full guardianonly custom
Name: "guardian\server"; Description: "Guardian Server: store snapshots on this PC for you and your team"; Types: full guardianonly
Name: "kwik"; Description: "Kwik: fast, shared dependency manager for Node.js projects"; Types: full kwikonly custom

[Tasks]
Name: "addpath"; Description: "Add Guardian and Kwik to PATH (use gdrn and kwik from any terminal)"; GroupDescription: "Command line:"
Name: "firewall"; Description: "Allow Guardian Server through Windows Firewall on private networks (port 8787)"; GroupDescription: "Guardian Server:"; Components: guardian\server; Check: IsAdminInstallMode; Flags: unchecked
Name: "nodert"; Description: "Download the latest LTS Node.js runtime for Kwik after setup (about 30 MB, needs internet)"; GroupDescription: "Kwik:"; Components: kwik; Flags: unchecked

[Files]
; Guardian (x64/arm64 builds, chosen by the machine)
Source: "payload\amd64\gdrn.exe"; DestDir: "{app}\guardian\bin"; Components: guardian; Check: not IsArm64; Flags: ignoreversion
Source: "payload\arm64\gdrn.exe"; DestDir: "{app}\guardian\bin"; Components: guardian; Check: IsArm64; Flags: ignoreversion
Source: "payload\amd64\guardian-server.exe"; DestDir: "{app}\guardian\bin"; Components: guardian\server; Check: not IsArm64; Flags: ignoreversion
Source: "payload\arm64\guardian-server.exe"; DestDir: "{app}\guardian\bin"; Components: guardian\server; Check: IsArm64; Flags: ignoreversion
Source: "scripts\start-guardian-server.cmd"; DestDir: "{app}\guardian\scripts"; Components: guardian\server; Flags: ignoreversion
Source: "scripts\create-admin.ps1"; DestDir: "{app}\guardian\scripts"; Components: guardian\server; Flags: ignoreversion
Source: "scripts\create-user.ps1"; DestDir: "{app}\guardian\scripts"; Components: guardian\server; Flags: ignoreversion
Source: "payload\info\guardian.txt"; DestDir: "{app}\docs"; DestName: "INSTALL-Guardian.txt"; Components: guardian; Flags: ignoreversion
; Kwik
Source: "payload\amd64\kwik.exe"; DestDir: "{app}\kwik\bin"; Components: kwik; Check: not IsArm64; Flags: ignoreversion
Source: "payload\arm64\kwik.exe"; DestDir: "{app}\kwik\bin"; Components: kwik; Check: IsArm64; Flags: ignoreversion
Source: "payload\info\kwik.txt"; DestDir: "{app}\docs"; DestName: "INSTALL-Kwik.txt"; Components: kwik; Flags: ignoreversion
; Wizard text (read by the setup program only, not installed)
Source: "payload\info\guardian.txt"; DestDir: "{tmp}"; Flags: dontcopy
Source: "payload\info\kwik.txt"; DestDir: "{tmp}"; Flags: dontcopy

[Icons]
Name: "{group}\Guardian Server"; Filename: "{app}\guardian\scripts\start-guardian-server.cmd"; WorkingDir: "{app}\guardian\scripts"; Components: guardian\server
Name: "{group}\Create Guardian admin user"; Filename: "{sys}\WindowsPowerShell\v1.0\powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\guardian\scripts\create-admin.ps1"""; Components: guardian\server
Name: "{group}\Create Guardian user (contributor)"; Filename: "{sys}\WindowsPowerShell\v1.0\powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\guardian\scripts\create-user.ps1"""; Components: guardian\server
Name: "{group}\Guardian guide"; Filename: "{app}\docs\INSTALL-Guardian.txt"; Components: guardian
Name: "{group}\Kwik guide"; Filename: "{app}\docs\INSTALL-Kwik.txt"; Components: kwik
Name: "{group}\Uninstall Guardian and Kwik"; Filename: "{uninstallexe}"

[Run]
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall add rule name=""Guardian Server"" dir=in action=allow protocol=TCP localport=8787 profile=private program=""{app}\guardian\bin\guardian-server.exe"""; Flags: runhidden waituntilterminated; Tasks: firewall; StatusMsg: "Allowing Guardian Server through Windows Firewall..."
; Shown in a console window so the user can see the download progress.
Filename: "{app}\kwik\bin\kwik.exe"; Parameters: "runtime install lts"; Flags: waituntilterminated; Tasks: nodert; StatusMsg: "Downloading Node.js (LTS) for Kwik..."
Filename: "{app}\docs\INSTALL-Guardian.txt"; Description: "Read the Guardian guide"; Flags: postinstall shellexec skipifsilent unchecked; Components: guardian
Filename: "{app}\docs\INSTALL-Kwik.txt"; Description: "Read the Kwik guide"; Flags: postinstall shellexec skipifsilent unchecked; Components: kwik

[UninstallRun]
Filename: "{sys}\netsh.exe"; Parameters: "advfirewall firewall delete rule name=""Guardian Server"""; Flags: runhidden; RunOnceId: "RemoveGuardianFirewallRule"

[Code]
const
  MachineEnvKey = 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';
  UserEnvKey = 'Environment';

var
  GuardianPage: TWizardPage;
  KwikPage: TWizardPage;

{ ---------- PATH helpers ---------- }

function EnvRootKey: Integer;
begin
  if IsAdminInstallMode then
    Result := HKEY_LOCAL_MACHINE
  else
    Result := HKEY_CURRENT_USER;
end;

function EnvSubKey: String;
begin
  if IsAdminInstallMode then
    Result := MachineEnvKey
  else
    Result := UserEnvKey;
end;

procedure EnvAddPath(Dir: String);
var
  Paths: String;
begin
  if not RegQueryStringValue(EnvRootKey, EnvSubKey, 'Path', Paths) then
    Paths := '';
  if Pos(';' + Uppercase(Dir) + ';', ';' + Uppercase(Paths) + ';') > 0 then
    Exit;
  if (Paths <> '') and (Paths[Length(Paths)] <> ';') then
    Paths := Paths + ';';
  Paths := Paths + Dir;
  RegWriteExpandStringValue(EnvRootKey, EnvSubKey, 'Path', Paths);
end;

procedure EnvRemovePath(Dir: String);
var
  Paths, Padded: String;
  P: Integer;
begin
  if not RegQueryStringValue(EnvRootKey, EnvSubKey, 'Path', Paths) then
    Exit;
  Padded := ';' + Paths + ';';
  P := Pos(';' + Uppercase(Dir) + ';', Uppercase(Padded));
  if P = 0 then
    Exit;
  Delete(Padded, P, Length(Dir) + 1);
  while (Padded <> '') and (Padded[1] = ';') do
    Delete(Padded, 1, 1);
  while (Padded <> '') and (Padded[Length(Padded)] = ';') do
    Delete(Padded, Length(Padded), 1);
  RegWriteExpandStringValue(EnvRootKey, EnvSubKey, 'Path', Padded);
end;

{ ---------- Wizard pages ---------- }

function CreateInfoPage(AfterID: Integer; const Title, Subtitle, TextFile: String): TWizardPage;
var
  Memo: TNewMemo;
begin
  Result := CreateCustomPage(AfterID, Title, Subtitle);
  ExtractTemporaryFile(TextFile);
  Memo := TNewMemo.Create(Result);
  Memo.Parent := Result.Surface;
  Memo.Left := 0;
  Memo.Top := 0;
  Memo.Width := Result.SurfaceWidth;
  Memo.Height := Result.SurfaceHeight;
  Memo.ReadOnly := True;
  Memo.ScrollBars := ssVertical;
  Memo.WordWrap := True;
  Memo.Lines.LoadFromFile(ExpandConstant('{tmp}\' + TextFile));
end;

procedure InitializeWizard;
begin
  GuardianPage := CreateInfoPage(wpSelectComponents, 'Guardian',
    'What Guardian does and what will be installed', 'guardian.txt');
  KwikPage := CreateInfoPage(GuardianPage.ID, 'Kwik',
    'What Kwik does and what will be installed', 'kwik.txt');
end;

function ShouldSkipPage(PageID: Integer): Boolean;
begin
  Result := False;
  if PageID = GuardianPage.ID then
    Result := not WizardIsComponentSelected('guardian')
  else if PageID = KwikPage.ID then
    Result := not WizardIsComponentSelected('kwik');
end;

{ The product pages confirm each product for installation. Nothing is copied
  until the final "Install" button on the Ready page. }
procedure CurPageChanged(CurPageID: Integer);
begin
  if CurPageID = GuardianPage.ID then
    WizardForm.NextButton.Caption := 'Install Guardian'
  else if CurPageID = KwikPage.ID then
    WizardForm.NextButton.Caption := 'Install Kwik'
  else if CurPageID = wpReady then
    WizardForm.NextButton.Caption := SetupMessage(msgButtonInstall)
  else if CurPageID <> wpFinished then
    WizardForm.NextButton.Caption := SetupMessage(msgButtonNext);
end;

function NextButtonClick(CurPageID: Integer): Boolean;
begin
  Result := True;
  if CurPageID = wpSelectComponents then
  begin
    if (not WizardIsComponentSelected('guardian')) and (not WizardIsComponentSelected('kwik')) then
    begin
      MsgBox('Please choose Guardian, Kwik, or both.', mbInformation, MB_OK);
      Result := False;
    end;
  end;
end;

{ ---------- Install and uninstall ---------- }

procedure CurStepChanged(CurStep: TSetupStep);
begin
  if (CurStep = ssPostInstall) and WizardIsTaskSelected('addpath') then
  begin
    if WizardIsComponentSelected('guardian') then
      EnvAddPath(ExpandConstant('{app}\guardian\bin'));
    if WizardIsComponentSelected('kwik') then
      EnvAddPath(ExpandConstant('{app}\kwik\bin'));
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usPostUninstall then
  begin
    EnvRemovePath(ExpandConstant('{app}\guardian\bin'));
    EnvRemovePath(ExpandConstant('{app}\kwik\bin'));
  end;
end;
