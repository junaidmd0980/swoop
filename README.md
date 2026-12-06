# Swoop

**Swoop** is a fast, secure, peer-to-peer file transfer CLI for local networks, written in Go. Send a file between two PCs on the same Wi-Fi or LAN with no cloud, no accounts and no internet connection.

It uses mDNS for zero-configuration peer discovery, ephemeral TLS 1.3 certificates with fingerprint pinning, and a PIN proof bound to the TLS session (`ExportKeyingMaterial`) to transfer files safely.

> **Current release:** Windows (x64). Run it natively in PowerShell or Windows Terminal, not inside WSL.

---

## Features

- **Zero-config discovery:** finds receivers on your network via mDNS (`_swoop._tcp`), advertising on every real network adapter.
- **Encrypted and pinned:** a fresh TLS 1.3 certificate is generated for each session, and its SHA-256 fingerprint is verified in constant time.
- **Session-bound PIN:** the 6-digit PIN is never sent. The sender sends an HMAC proof tied to the active TLS session, which blocks replay and man-in-the-middle relaying.
- **Receiver approval:** nothing is saved until the receiver reviews the filename, size and hash and accepts.
- **Integrity and path safety:** filenames are validated against path traversal and reserved Windows names, uploads stream to `.part` files, and the SHA-256 digest is verified before the file is committed.
- **Clear results:** the receiver confirms each saved file (`[OK] Received and verified`) or reports why a transfer failed, and exits when done.
- **Rate limited, single-use tokens:** protects against PIN brute-forcing, and upload tokens expire after 60 seconds and work once.

---

## Download

Get the latest `swoop-windows-amd64.exe` from the [Releases page](https://github.com/junaidmd0980/swoop/releases).

Verify the download with `checksums.txt`:

```powershell
certutil -hashfile swoop-windows-amd64.exe SHA256
```

Windows SmartScreen may warn about the unsigned binary. Click **More info > Run anyway**.

### Build from source

Requires Go 1.22 or newer.

```powershell
git clone https://github.com/junaidmd0980/swoop
cd swoop
go mod tidy
go build -o swoop.exe ./cmd/swoop
```

---

## First-time setup (Windows)

On the receiving PC, Windows Firewall asks whether to allow `swoop.exe` the first time you run it. Click **Allow access** and tick **Private networks**. This happens once per program location.

If you missed the prompt, open **Allow an app through Windows Firewall**, add `swoop.exe`, and tick **Private**. Also make sure your Wi-Fi is set to the **Private** network profile. Do the same on the sending PC if discovery finds nothing.

---

## Usage

Run these in **PowerShell** or **Windows Terminal**, in the folder that contains the `.exe`.

### 1. Receive a file

```powershell
.\swoop.exe -mode=receive -out=.\received
```

Swoop prints a certificate fingerprint, a 6-digit PIN, your LAN address, and a ready-to-copy manual command, then waits:

```text
Swoop receiver ready on port 8443
  Fingerprint: a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60
  PIN:         734644
  Manual:      swoop -mode=send -file=<path> -addr=192.168.1.25:8443 -fp=a548d0c2...

mDNS: advertising on Wi-Fi [192.168.1.25]
```

When a sender connects, check the details and type `y` to accept:

```text
Incoming transfer from 192.168.1.42:51920:
  File:   Resume.pdf
  Size:   245.3 KiB (251187 bytes)
  SHA256: 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
Accept transfer? [y/N]: y
Accepted. Receiving...

[OK] Received and verified: received\Resume.pdf (245.3 KiB)
Done. Exiting.
```

By default the receiver exits after one successful transfer. Add `-keep-open` to keep receiving files until you press Ctrl+C.

### 2. Send a file (automatic discovery)

```powershell
.\swoop.exe -mode=send -file=C:\path\to\Resume.pdf
```

1. Choose the receiver from the list of discovered peers.
2. Enter the 6-digit PIN shown on the receiver.
3. Wait for the receiver to accept, and watch the progress bar finish.

### 3. Send a file (manual address and fingerprint)

If discovery finds nothing, use the `Manual:` line printed by the receiver:

```powershell
.\swoop.exe -mode=send `
  -file=C:\path\to\Resume.pdf `
  -addr=192.168.1.25:8443 `
  -fp=a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60
```

To test on a single machine, use `-addr=127.0.0.1:8443`.

---

## CLI flags

| Flag | Mode | Default | Description |
| :--- | :--- | :--- | :--- |
| `-mode` | Both | *(required)* | `receive` or `send` |
| `-port` | `receive` | `8443` | TCP port to listen on |
| `-out` | `receive` | `.` | Directory where accepted files are saved |
| `-keep-open` | `receive` | `false` | Keep listening after a transfer completes |
| `-file` | `send` | *(required)* | Path to the file to send |
| `-addr` | `send` | `""` | Receiver `host:port` (skips mDNS discovery) |
| `-fp` | `send` | `""` | Receiver SHA-256 certificate fingerprint (required with `-addr`) |
| `-timeout` | `send` | `5s` | How long to scan for mDNS peers |

---

## Troubleshooting

**"No peers found"**

1. Make sure both PCs are on the same Wi-Fi or LAN, and that the network is set to **Private**.
2. Allow `swoop.exe` through Windows Firewall on **both** PCs. The sender needs to receive discovery replies too.
3. Check the receiver's startup line. It should show your real adapter and a `192.168.x.x` style address. A `172.x.x.x` address means you are running inside WSL, which can't be reached from other devices.
4. Try the manual command (`-addr` and `-fp`). If it works, only mDNS is blocked.
5. Run `ping <receiver IP>` from the sender. If ping fails, the network blocks device-to-device traffic (client isolation, common on guest and public Wi-Fi). Use a phone hotspot or a router that allows it.

**"Certificate fingerprint mismatch"**

The fingerprint changes every time the receiver starts. Use the one from the current run, and be cautious if it changes unexpectedly.

**"Invalid PIN" / "too many attempts"**

Check the PIN on the receiver. After repeated failures the receiver temporarily blocks your address.

---

## Platform notes

- **WSL2:** WSL2 runs behind a virtual network, so other devices can't reach it. To transfer between PCs, run the native Windows `swoop.exe`. To build it from WSL: `CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o swoop.exe ./cmd/swoop`.
- **Accessing Windows files from WSL2:** use `/mnt/c/Users/<username>/...`.
- **Other systems:** the code is portable Go, so it can be built for Linux and macOS, but releases currently target Windows only.

---

## Known limitations

- Single file per transfer, no resume.
- Command-line only for now (a desktop app is planned).
- Both PCs must be on the same network segment, with no client isolation.
- Discovery uses multicast mDNS. Some networks block it, so keep `-addr` and `-fp` as a fallback.

---

## Project structure

```text
swoop/
├── cmd/swoop/          # CLI entrypoint and flag wiring
├── internal/
│   ├── crypto/         # Ephemeral TLS certs, PIN/token generation, EKM HMAC proofs
│   ├── discovery/      # mDNS advertisement and peer discovery (per network interface)
│   ├── protocol/       # Shared JSON payloads and peer types
│   ├── transfer/       # HTTPS receiver, sender, rate limiter, filename sanitizer, progress reader
│   └── ui/             # Terminal prompts and single-line progress bar
└── go.mod
```

---

## License

Released under the [MIT License](LICENSE).
