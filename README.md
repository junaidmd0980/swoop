# Swoop

**Swoop** is a fast, secure, peer-to-peer local network file transfer CLI written in Go. It uses mDNS for zero-configuration peer discovery, ephemeral TLS 1.3 certificates with fingerprint pinning, and TLS session-bound PIN verification (`ExportKeyingMaterial`) to transfer files safely over LAN.

---

## Features

- **Zero-Config Discovery:** Automatically finds receivers on your local network via mDNS (`_swoop._tcp`).
- **End-to-End Encrypted & Pinned:** Generates an ephemeral TLS 1.3 certificate per session and verifies SHA-256 certificate fingerprints in constant time.
- **Session-Bound PIN Authentication:** Binds the 6-digit PIN HMAC proof directly to the active TLS session using RFC 5705 / RFC 8446 `ExportKeyingMaterial` to prevent replay and MITM attacks.
- **Integrity & Path Safety:** Validates filenames against path traversal and reserved OS names, streams uploads to `.part` files, and verifies SHA-256 digests before committing.
- **Rate Limited & Single-Use Tokens:** Protects the receiver against PIN brute-forcing and enforces single-use, 60-second upload tokens.

---

## Installation

### Prerequisites
- Go 1.22 or newer

### Build from Source

```bash
git clone https://github.com/junaidmd0980/swoop
cd swoop
go mod tidy
go build -o swoop ./cmd/swoop
```

*(On Windows, build with `go build -o swoop.exe ./cmd/swoop`.)*

---

## Usage

### 1. Receive a File

Start Swoop in **receive** mode on the destination machine:

```bash
./swoop -mode=receive -port=8443 -out=./received
```

Swoop will print a **Certificate Fingerprint** and a **6-digit PIN**, advertise itself over mDNS, and wait for incoming transfer offers:

```text
Swoop receiver ready on port 8443
  Fingerprint: a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60
  PIN:         734644
```

When a sender initiates a transfer, inspect the filename, size, and SHA-256 hash, then type `y` to accept:

```text
Incoming transfer from 192.168.1.42:51920:
  File:   Resume.pdf
  Size:   245.3 KiB (251187 bytes)
  SHA256: 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
Accept transfer? [y/N]: y
```

---

### 2. Send a File (Automatic mDNS Discovery)

On the sending machine, point `-file` to the file you want to send:

```bash
./swoop -mode=send -file=/path/to/Resume.pdf
```

1. Select the receiver from the discovered peer menu.
2. Enter the **6-digit PIN** displayed on the receiver.
3. Wait for the receiver to confirm (`y`), and watch the live progress bar complete.

---

### 3. Send a File (Manual Address & Fingerprint)

If mDNS multicast is blocked by your router, VPN, or WSL2 network bridge, connect directly using `-addr` and `-fp`:

```bash
./swoop -mode=send \
  -file=/path/to/Resume.pdf \
  -addr=192.168.1.25:8443 \
  -fp=a548d0c24c78c0c73d6174bdcb9d7757cddb1d8addde37fa64a1a1edea004c60
```

*(To test locally on the same machine, use `-addr=127.0.0.1:8443`.)*

---

## CLI Flags

| Flag | Mode | Default | Description |
| :--- | :--- | :--- | :--- |
| `-mode` | Both | *(required)* | Operation mode: `receive` or `send` |
| `-port` | `receive` | `8443` | TCP port to listen on |
| `-out` | `receive` | `.` | Directory where accepted files are saved |
| `-file` | `send` | *(required)* | Path to the file to send |
| `-addr` | `send` | `""` | Manual receiver `host:port` (skips mDNS discovery) |
| `-fp` | `send` | `""` | Receiver SHA-256 certificate fingerprint (required with `-addr`) |
| `-timeout` | `send` | `3s` | Duration to scan for mDNS peers |

---

## Platform Notes (WSL2)

- **Accessing Windows files from WSL2:** Use `/mnt/c/Users/<username>/...` instead of `C:\Users\...`.
- **Cross-device LAN transfers on WSL2:** Because WSL2 runs behind a virtual NAT, other devices on your Wi-Fi cannot directly reach WSL2's internal IP. To receive files from another device on your LAN, build the native Windows binary (`GOOS=windows go build -o swoop.exe ./cmd/swoop`) and run `swoop.exe` in Windows Terminal / PowerShell.

---

## Project Structure

```text
swoop/
├── cmd/swoop/          # CLI entrypoint & flag wiring
├── internal/
│   ├── crypto/         # Ephemeral TLS certs, PIN/token generation, EKM HMAC proofs
│   ├── discovery/      # mDNS service advertisement & peer discovery
│   ├── protocol/       # Shared JSON payloads & peer types
│   ├── transfer/       # HTTPS receiver, sender, rate limiter, filename sanitizer, progress reader
│   └── ui/             # Terminal prompts & single-line progress bar
└── go.mod
```
