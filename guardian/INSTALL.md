# Guardian

**Developed by Drexx Technologies**

## What Guardian does

Guardian keeps safe, restorable copies of your code projects. You take a snapshot of a project, push it to a Guardian server on your own network, and later pull the exact same project back on any machine.

- **Snapshots are permanent.** Once saved, a snapshot never changes. You can always go back to exactly what you had.
- **Your data stays with you.** The server runs on your own PC or office network. Nothing goes to the cloud.
- **Secrets stay out.** Files such as `.env`, private keys and credentials are never uploaded by default.
- **Small and fast.** Identical files are stored only once, so repeated snapshots cost very little space.
- **Teams.** Whoever creates a project is its creator. Everyone else is a contributor: they can read everything, and what they push waits for the creator to approve.

Typical uses: move a project between your laptop and desktop, keep a version history before a risky change, or give a teammate the exact state of a project.

## What gets installed

| Part | What it is |
|---|---|
| `gdrn` | The Guardian command line tool. Every developer needs this. |
| `guardian-server` (optional) | The server that stores snapshots. Install it on one PC that others can reach. |

If you only want to push and pull snapshots to a server somebody else runs, install `gdrn` only.

## Requirements

- Windows 10 or 11 (64-bit Intel/AMD or ARM64).
- About 30 MB of disk space for the programs, plus space for your snapshots.
- For a server that other computers connect to: both computers on the same network, and port 8787 allowed through the firewall.

## After installing

### If you installed the server

1. Open the Start Menu and run **Create Guardian admin user**. Pick a username and a password of at least 8 characters.
2. Run **Guardian Server** from the Start Menu. Leave that window open while people use the server. Close it (or press Ctrl+C) to stop.
3. Your snapshot data lives in `%LOCALAPPDATA%\Guardian\data`. Back this folder up.

### Using Guardian on a project

Open a terminal (PowerShell or Command Prompt) in your project folder:

```
gdrn init
gdrn connect <server-address>
gdrn login
gdrn push --version 1.0.0
gdrn status
```

On another machine:

```
gdrn connect <server-address>
gdrn login
gdrn pull my-project@1.0.0
```

Versions can be pushed as alpha, beta or release candidate builds, and a version that already exists gets -a, -b and so on:

```
gdrn push --version 1.0.7 --beta
gdrn push --version 1.0.7
```

If you are a contributor (you did not create the project), push with a note and the creator will see it:

```
gdrn push -m "Fix the login bug"
```

If you are the creator, review contributions like this:

```
gdrn pending
gdrn pending pull 1
gdrn push --version 1.0.8 --approve 1
```

To free disk space used by local snapshot archives (they are rebuilt when needed):

```
gdrn clean --dry-run
gdrn clean
```

To see what changed since your last push, and to save just those files:

```
gdrn diff
gdrn diff --zip ..\changes.zip
```

Use `gdrn --help` to see every command. Add `--json` to any command for scripts.

## Safety notes

- Guardian never uploads secrets by default. Check `.guardianignore` in your project if you want to add more rules.
- Passwords are stored hashed on the server. Tokens are never printed.
- The server speaks plain HTTP on your network. Do not expose port 8787 to the internet. Put it behind a VPN or an HTTPS reverse proxy if you need remote access.

## Uninstalling

Use **Settings, Apps** (or the Start Menu Uninstall shortcut). Your snapshot data in `%LOCALAPPDATA%\Guardian\data` is left in place so you never lose backups by accident. Delete that folder yourself if you want it gone.
