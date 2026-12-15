# Swoop

**Swoop** sends files and folders directly from one PC to another on the same Wi-Fi or LAN. Nothing goes through the internet, and there are no accounts, no cloud and no servers. It is written in Go and comes in two forms: a **desktop app** with a simple window, and a **command-line tool**.

Everything is encrypted with TLS 1.3, each PC is verified by its certificate fingerprint, and the sender proves it knows a one-time PIN without ever sending it. The receiver has to accept every transfer, and every file is checked with SHA-256 before it is saved.

> **Platform:** Windows 10 and 11 (x64). The code is portable Go and can be built for other systems, but releases currently target Windows.

---

## Features

- **Desktop app and CLI**, using the same transfer engine.
- **Files and whole folders** in one transfer, with the folder structure kept.
- **Automatic discovery** of PCs on your network (mDNS), plus a manual address option for networks that block it.
- **Encrypted and verified:** a fresh TLS 1.3 certificate for each session, pinned by its SHA-256 fingerprint.
- **One-time PIN** that is never sent over the network. It is checked with an HMAC tied to the TLS session.
- **You decide what you receive:** a dialog shows who is sending, how many files, and how big, and you choose Accept or Decline.
- **Integrity:** each file is hashed with SHA-256 and verified. Nothing appears in your folder unless every file is complete and correct.
- **Live progress** with bytes transferred, speed and time left, and **Cancel** on both the sending and receiving side.
- **Desktop extras:** drag and drop, transfer history, device name and save folder settings, a built-in network check, and light and dark themes that follow Windows.
- **Safe by design:** filenames are validated against path traversal and reserved Windows names, PIN guessing is rate limited, and upload tokens work once and expire after 60 seconds.

---

## Download

Get the latest files from the [Releases page](https://github.com/junaidmd0980/swoop/releases).

| File | What it is | Best for |
|---|---|---|
| `Swoop-Setup-<version>.exe` | Desktop app installer | Most people. It adds a Start menu shortcut and a Windows Firewall rule, so there is no firewall popup. |
| `Swoop-<version>-portable.exe` | Desktop app, no installation | Running from a USB drive or without admin rights. |
| `swoop-cli-<version>-windows-amd64.exe` | Command-line tool | Terminals, scripts and servers. |
| `checksums.txt` | SHA-256 of each file | Verifying your download. |

Verify a download in PowerShell:

```powershell
certutil -hashfile Swoop-Setup-0.2.0.exe SHA256
```

The result must match the line for that file in `checksums.txt`.

**SmartScreen:** the files are not code signed yet, so Windows may show "Windows protected your PC". Click **More info**, then **Run anyway**.

**Important:** both PCs should run the same version. Version 0.2.0 and later cannot exchange files with 0.1.0.

---

## Desktop app

### Receive files

1. Open Swoop and click the **Receive** tab, then **Start receiving**.
2. Read the **PIN** to the sender, or let them look at your screen.
3. When the sender connects, a dialog shows their device name, the files and the total size. Click **Accept**.
4. Watch the progress. You can click **Cancel transfer** at any time.
5. When it finishes, click **Open folder** to see your files.

Received files are saved in the folder shown under **Saved to**. You can change it there or in Settings.

### Send files

1. Open the **Send** tab.
2. Drag files or folders into the window, or use **Add files** and **Add folder**.
3. Pick the receiving PC from the list. If it isn't listed, click **Enter address** and use the address and fingerprint the receiver shows under *Connect by address instead*.
4. Type the **PIN** shown on the receiving PC and click **Send**.

### History, settings and help

- **History** lists past transfers with the device name, files, size and result. Click a row for the IP address, exact time, file names and an **Open folder** button.
- **Settings** (the sliders icon, top right) lets you change the **device name** that other PCs see and the **save folder**.
- **Help** is in Settings: a checklist for "can't find another PC" and a **Test network** button that shows your network adapters and which PCs it can see.
- **About** shows the version and a link to this project.

Your settings and history are stored in `%AppData%\Swoop` (`config.json` and `history.json`). Delete that folder to reset the app.

---

## Command line

The CLI is a single `.exe`. Run it in **PowerShell** or **Windows Terminal**, in the folder that contains it. It is shown below as `swoop-cli.exe`; use the name of the file you downloaded.

### Receive

```powershell
.\swoop-cli.exe -mode=receive -out=.\received
```

It prints a fingerprint, a PIN and your LAN address, then waits:

```text
Swoop receiver ready on port 8443
  Fingerprint: a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60
  PIN:         734644
  Manual:      swoop -mode=send -addr=192.168.1.25:8443 -fp=a548d0c2... <files or folders>
```

When a sender connects, check the details and type `y`:

```text
Incoming transfer from 192.168.1.42:51920:
  Device: LAPTOP-JUNAID
  2 file(s), 12.4 MiB total
  - Resume.pdf (245.3 KiB)
  - photos/trip.jpg (12.2 MiB)
Accept transfer? [y/N]: y
Accepted. Receiving...

[OK] Received and verified: Resume.pdf, photos (12.4 MiB total)
Done. Exiting.
```

The receiver exits after one successful transfer. Add `-keep-open` to keep receiving until you press Ctrl+C.

### Send

List any number of files and folders after the flags:

```powershell
.\swoop-cli.exe -mode=send C:\Users\me\Photos "C:\Users\me\My Notes.txt" C:\Work\Project
```

Pick the receiver from the list, enter the PIN, and wait for the receiver to accept. Put all flags **before** the file and folder names, and use quotes around paths that contain spaces.

### Send by address

If discovery finds nothing, use the `Manual:` line the receiver printed:

```powershell
.\swoop-cli.exe -mode=send `
  -addr=192.168.1.25:8443 `
  -fp=a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60 `
  C:\Users\me\Photos
```

### Flags

| Flag | Mode | Default | Description |
| :--- | :--- | :--- | :--- |
| `-mode` | Both | *(required)* | `receive` or `send` |
| `-port` | `receive` | `8443` | TCP port to listen on |
| `-out` | `receive` | `.` | Folder where accepted files are saved |
| `-keep-open` | `receive` | `false` | Keep listening after a transfer completes |
| `-file` | `send` | | A file or folder to send (you can also list paths at the end) |
| `-addr` | `send` | | Receiver `host:port`, which skips discovery |
| `-fp` | `send` | | Receiver certificate fingerprint (required with `-addr`) |
| `-timeout` | `send` | `5s` | How long to scan for PCs |

---

## First-time setup

- **Installer:** nothing to do. It adds the firewall rule for you.
- **Portable app and CLI:** Windows Firewall asks about network access the first time the receiver starts. Click **Allow access** and tick **Private networks**. If you missed it, open *Allow an app through Windows Firewall* and allow the program.
- **Network type:** set your Wi-Fi to **Private** in Windows settings. Public networks block incoming connections.
- **Ports used:** TCP 8443 (transfers) and UDP 5353 (discovery). Allowing the program covers both.

---

## Troubleshooting

**The other PC doesn't appear in the list**

1. Both PCs must be on the same Wi-Fi or LAN, and both must be set to **Private**.
2. The other PC must have Swoop open in Receive mode.
3. Allow Swoop through Windows Firewall on **both** PCs. The sender also needs to receive discovery replies.
4. Open **Settings, then Test network** in the desktop app. It shows which adapters Swoop uses and which PCs it can see.
5. Try **Enter address** (or `-addr` and `-fp` in the CLI). If that works, only discovery is blocked.
6. Run `ping <other PC's IP>`. If ping fails, the network blocks device-to-device traffic (client isolation, common on guest and public Wi-Fi). Use a phone hotspot or another network.
7. Don't run the CLI inside **WSL**. WSL has its own virtual network that other PCs can't reach. Use the Windows build.

**"Invalid PIN" or "too many attempts"**

Check the PIN on the receiver. After 5 wrong attempts the receiver temporarily blocks your address.

**"Certificate fingerprint mismatch"**

The fingerprint changes every time the receiver starts. Use the one from the current session, and be careful if it changes unexpectedly.

**"Incompatible Swoop version"**

Update Swoop on both PCs.

---

## How it works and how it is protected

1. **Discovery:** a receiver announces itself on the local network (mDNS) with its name and certificate fingerprint. Swoop does this on every real network adapter, so VPNs and WSL don't hide it.
2. **Encryption and identity:** each session creates a new TLS 1.3 certificate that exists only in memory. The sender checks that the receiver's certificate matches the fingerprint exactly before sending anything.
3. **PIN proof:** the 6-digit PIN is never sent. The sender sends an HMAC made from the PIN, the list of files, and secret bytes derived from that specific TLS session (`ExportKeyingMaterial`). A fake receiver cannot reuse it against the real one.
4. **Consent:** the receiver sees the sender's name, the files and the total size, and must accept.
5. **Transfer:** files are uploaded one at a time into a hidden temporary folder, each checked against its SHA-256 hash. Only when all files pass are they moved into your save folder. If anything fails or you cancel, the temporary folder is deleted.
6. **Limits:** filenames and paths are validated (no `..`, drive letters, reserved Windows names or control characters), uploads cannot exceed the size that was offered, PIN attempts are rate limited per address, and upload tokens are single-use and expire after 60 seconds.

Swoop has not had an independent security audit. It is designed for trusted local networks, such as your home, office or school.

---

## Build from source

### Command-line tool

Requires Go (see `go.mod` for the version).

```powershell
git clone https://github.com/junaidmd0980/swoop
cd swoop
go build -o swoop-cli.exe ./cmd/swoop
```

### Desktop app

Requires Go, [Node.js](https://nodejs.org) LTS and the [Wails CLI](https://wails.io). Run `wails doctor` to check your setup.

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@latest
cd gui
wails dev                  # run with live reload
wails build                # builds build\bin\swoop.exe
wails build -clean -nsis   # also builds the installer (requires NSIS)
```

Build on Windows, not in WSL, so the window and network behave correctly.

### Tests

```powershell
go test ./...
```

---

## Project structure

```text
swoop/
├── cmd/swoop/          # Command-line tool
├── gui/                # Desktop app (Wails): Go wrapper and Svelte frontend
│   ├── app.go, main.go
│   └── frontend/src/   # App.svelte, style.css
└── internal/
    ├── app/            # Service layer used by the desktop app (settings, history, events)
    ├── crypto/         # Ephemeral certificates, PIN and token helpers, session-bound proof
    ├── discovery/      # mDNS advertisement and discovery per network adapter
    ├── protocol/       # Shared message types
    ├── transfer/       # HTTPS receiver and sender, manifest checks, rate limiter, progress
    └── ui/             # Terminal prompts and progress bar for the CLI
```

---

## Known limitations

- Windows only for now, and the binaries are not code signed.
- No resume. An interrupted transfer starts again from the beginning.
- Empty folders are not sent, only files.
- The receiver does not yet check free disk space before accepting.
- Both PCs must be on the same network segment, with no client isolation.
- Discovery uses multicast, which some networks block. The manual address option always works if the PCs can reach each other.

---

## License

Released under the [MIT License](LICENSE).
