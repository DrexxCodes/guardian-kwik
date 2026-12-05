# Guardian and Kwik installer (Windows)

**Developed by Drexx Technologies**

This folder builds `GuardianKwik-Setup-<version>.exe`, a single Windows installer that lets people install **Guardian**, **Kwik**, or **both**.

> **Status:** the installer script was written and statically checked (every file it references exists, every component name is consistent), and the programs and wizard text it packages were built for real. The script itself has **not been compiled or run** in the environment it was written in (no Inno Setup there). Follow the test checklist at the end the first time you build it.

---

## Part 1: Installing (for end users)

### What you need

- Windows 10 or Windows 11, 64-bit Intel/AMD or ARM64.
- About 50 MB of free disk space for the programs.
- Administrator rights if you want to install for everyone on the PC. You can also choose **Install for me only**, which needs no administrator rights.

### Step by step

1. Double-click `GuardianKwik-Setup-<version>.exe`.
2. If Windows shows **"Windows protected your PC"** (SmartScreen), the installer is not code signed yet. Click **More info**, then **Run anyway**, but only if you got the file from someone you trust.
3. Choose **Install for all users** (administrator) or **Install for me only**.
4. **Welcome** page: click **Next**.
5. **Select Components** page: choose what to install.

   | Choice | What you get |
   |---|---|
   | Guardian and Kwik (recommended) | Everything below |
   | Guardian only | `gdrn` command and the optional Guardian Server |
   | Kwik only | `kwik` command |
   | Custom | Tick exactly what you want |

   Under Guardian there is a separate tick for **Guardian Server**. Install the server on one PC that others will connect to. Everyone else only needs the `gdrn` command.
6. **About Guardian** page (shown only if you chose Guardian): read what Guardian does and what will be installed, then click **Install Guardian**. Nothing is copied yet. This button confirms Guardian for the final install.
7. **About Kwik** page (shown only if you chose Kwik): the same for Kwik. Click **Install Kwik**.
8. **Select Additional Tasks** page:

   | Task | Default | What it does |
   |---|---|---|
   | Add Guardian and Kwik to PATH | on | Lets you type `gdrn` and `kwik` in any terminal |
   | Allow Guardian Server through Windows Firewall | off, admin only | Opens TCP port 8787 on **private** networks so other PCs can reach the server |
   | Download the latest LTS Node.js runtime for Kwik | off | Runs `kwik runtime install lts` at the end (about 30 MB, needs internet) |
9. **Ready to Install** page: review the summary, then click **Install**. This is the final installation step.
10. **Finish**: optionally open the Guardian or Kwik guide, then click **Finish**.

Open a **new** terminal window after installing so the updated PATH is picked up, then check:

```
gdrn --version
kwik --version
```

### Where things are installed

| What | Location |
|---|---|
| Programs (all users) | `C:\Program Files\Drexx Technologies\Guardian and Kwik\` |
| Programs (me only) | `%LOCALAPPDATA%\Programs\Drexx Technologies\Guardian and Kwik\` |
| `gdrn.exe`, `guardian-server.exe` | `...\guardian\bin\` |
| `kwik.exe` | `...\kwik\bin\` |
| Guides | `...\docs\INSTALL-Guardian.txt` and `INSTALL-Kwik.txt` |
| Guardian server data (snapshots, users) | `%LOCALAPPDATA%\Guardian\data` |
| Kwik package store and Node runtimes | `%USERPROFILE%\.kwik` |
| Start Menu | **Drexx Technologies**: Guardian Server, Create Guardian admin user, guides, Uninstall |

### First steps after installing

**Guardian server (only on the PC that hosts snapshots):**

1. Start Menu, **Create Guardian admin user**. Choose a username and a password of at least 8 characters.
2. Start Menu, **Guardian Server**. Leave the window open. Press Ctrl+C to stop it.
3. On any PC with `gdrn`: `gdrn connect <server-pc-name-or-ip>`, then `gdrn login`.

**Kwik:**

```
cd my-project
kwik init
kwik add react
kwik install
kwik run build
```

Run `kwik runtime install lts` once if you do not have Node.js installed.

### Silent install (for IT, scripts, CI)

```
GuardianKwik-Setup-0.3.0.exe /VERYSILENT /SUPPRESSMSGBOXES /NORESTART ^
  /COMPONENTS="guardian,guardian\server,kwik" /TASKS="addpath"
```

| Switch | Meaning |
|---|---|
| `/VERYSILENT` | No wizard, no progress window |
| `/ALLUSERS` or `/CURRENTUSER` | Install for everyone (needs admin) or for the current user |
| `/COMPONENTS="..."` | Comma separated: `guardian`, `guardian\server`, `kwik` |
| `/TASKS="..."` | Comma separated: `addpath`, `firewall`, `nodert` |
| `/DIR="C:\Tools\GK"` | Install location |
| `/LOG="setup.log"` | Write a log, useful when troubleshooting |

Examples: Kwik only: `/COMPONENTS="kwik" /TASKS="addpath"`. Guardian client only: `/COMPONENTS="guardian"`.

### Upgrading

Run the newer installer. It upgrades in place and keeps your settings, snapshot data, Kwik store and runtimes.

### Uninstalling

**Settings, Apps, Installed apps**, find **Guardian and Kwik**, **Uninstall**. Or use the Start Menu shortcut.

The uninstaller removes the programs, the PATH entries and the firewall rule. It deliberately **keeps** your data so a backup is never lost by accident:

- `%LOCALAPPDATA%\Guardian\data` (snapshots and users)
- `%USERPROFILE%\.kwik` (package store and runtimes)

Delete those folders yourself to reclaim the space. Your Node projects keep working because their `node_modules` folders are ordinary files.

### Troubleshooting

| Problem | Fix |
|---|---|
| `'kwik' is not recognized` | Close the terminal and open a new one. If it still fails, re-run the installer with the PATH task ticked, or run `"C:\Program Files\Drexx Technologies\Guardian and Kwik\kwik\bin\kwik.exe" --version`. |
| SmartScreen warning | Expected until the installer is code signed. Click More info, Run anyway. |
| Other PCs cannot reach the Guardian server | Tick the firewall task, or allow TCP 8787 yourself. Check both PCs are on the same private network and use the server's name or IP. The server speaks plain HTTP: do not expose it to the internet. |
| `Port 8787 already in use` | Another program uses it. Set `GUARDIAN_ADDR=:9000` before starting the server, and use that port in `gdrn connect`. |
| Antivirus quarantines an `.exe` | Unsigned Go programs are sometimes flagged. Add an exclusion for the install folder, or build and sign the installer yourself (Part 2). |
| `kwik runtime install` fails | Needs internet access to nodejs.org. Behind a proxy set `HTTPS_PROXY`. |
| `kwik add` says the registry is unavailable | Check the network, or use `--registry <url>` for a mirror. |
| Installer fails part way | Run it again with `/LOG="%TEMP%\gk-setup.log"` and read the log. |

---

## Part 2: Building the installer (for maintainers)

### Requirements (on Windows)

- [Go](https://go.dev/dl/) 1.24 or newer.
- [Inno Setup](https://jrsoftware.org/isdl.php) **6.3 or newer** (needed for the `x64compatible`/`arm64` architecture settings).

### One command

From PowerShell in this folder:

```powershell
.\build.ps1 -Version 0.3.0
```

It cross-compiles `gdrn.exe`, `guardian-server.exe` and `kwik.exe` for `amd64` and `arm64` into `payload\`, converts `guardian\INSTALL.md` and `kwik\INSTALL.md` into the wizard text, then runs `ISCC.exe`. The result is `output\GuardianKwik-Setup-0.3.0.exe`.

Options: `-GuardianVersion 0.1.0`, `-KwikVersion 0.2.0`, `-Iscc "D:\Tools\Inno\ISCC.exe"`.

### Building the payload on Linux or macOS

The Go programs cross-compile anywhere, but Inno Setup itself runs on Windows (or under Wine):

```bash
cd installer
./build.sh                      # fills payload/
# then on Windows, in this folder:
ISCC.exe /DMyAppVersion=0.3.0 GuardianKwik.iss
```

### What is in this folder

| Path | Purpose |
|---|---|
| `GuardianKwik.iss` | The Inno Setup script |
| `build.ps1`, `build.sh` | Build the payload (and compile, on Windows) |
| `scripts/start-guardian-server.cmd` | Start Menu launcher for the server. Sets `GUARDIAN_DATA` to `%LOCALAPPDATA%\Guardian\data` unless already set |
| `scripts/create-admin.ps1` | Creates the first admin, reading the password without echoing it |
| `scripts/create-user.ps1` | Creates a regular user (a contributor), same prompt; the Start menu has a shortcut for each |
| `tools/mdtotxt/` | Small Go tool that turns `INSTALL.md` into plain ASCII text for the wizard |
| `payload/` | Generated. Binaries and wizard text. Git-ignored |
| `output/` | Generated installer. Git-ignored |

### How the wizard works

- **Select Components** is Inno's standard page with three components: `guardian`, `guardian\server` (child of Guardian) and `kwik`, plus four setup types (Guardian and Kwik, Guardian only, Kwik only, Custom).
- Two custom pages follow, **About Guardian** and **About Kwik**. They show the text generated from the `INSTALL.md` files and are skipped when that product is not selected. Their button reads *Install Guardian* and *Install Kwik*: it confirms the product and moves to the next page. Files are copied only after the final **Install** button on the Ready page.
- Programs are placed under `{app}\guardian\bin` and `{app}\kwik\bin`. If the PATH task is ticked, the matching folders are added to the machine PATH (admin install) or the user PATH (current-user install), and removed again on uninstall.
- Architecture is picked at install time: ARM64 machines get the `arm64` builds, everything else the `amd64` builds.

### Changing the wizard text

Edit `guardian/INSTALL.md` or `kwik/INSTALL.md` and rebuild. Supported markdown: headings (`#`, `##`, `###`), paragraphs, `-` lists, `**bold**`, `` `code` ``, fenced code blocks, simple tables and links. Everything is converted to ASCII.

### Code signing (recommended before sharing)

Unsigned installers trigger SmartScreen. With a code signing certificate:

1. In Inno Setup, **Tools, Configure Sign Tools**, add a tool named `signtool` with a command like `signtool.exe sign /f "C:\certs\drexx.pfx" /p $pwd /tr http://timestamp.digicert.com /td sha256 /fd sha256 $f`.
2. Add `SignTool=signtool` and `SignedUninstaller=yes` to the `[Setup]` section.
3. Sign `payload\*\*.exe` too if you want the individual programs signed.

Never commit certificates or passwords.

### Test checklist (do this on a clean Windows VM)

1. Build succeeds and the installer opens.
2. Components page: unticking both Guardian and Kwik blocks Next with a message.
3. Choosing **Kwik only** skips the Guardian page. Choosing **Guardian only** skips the Kwik page.
4. Both pages show readable text with no broken characters, and the button captions read *Install Guardian* and *Install Kwik*. The Ready page shows *Install*.
5. After install, in a new terminal: `gdrn --version`, `guardian-server --version`, `kwik --version`.
6. PATH task: entries appear once (re-run the installer to confirm no duplicates).
7. Start Menu: **Create Guardian admin user** works and **Guardian Server** starts and listens on 8787 (`curl http://localhost:8787/v1/health`).
8. Firewall task (admin install): `netsh advfirewall firewall show rule name="Guardian Server"` shows the rule.
9. Node task: `kwik runtime list` shows a runtime.
10. A real project: `kwik init`, `kwik add left-pad`, `kwik run` a script. This also exercises the `.cmd` shims for `node_modules\.bin`.
11. Silent install with `/COMPONENTS="kwik" /TASKS="addpath"` installs only Kwik.
12. Uninstall removes programs, PATH entries and the firewall rule, and keeps `%LOCALAPPDATA%\Guardian\data` and `%USERPROFILE%\.kwik`.
