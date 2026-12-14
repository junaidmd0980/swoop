package main

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/discovery"
	"github.com/junaidmd0980/swoop/internal/protocol"
	"github.com/junaidmd0980/swoop/internal/transfer"
	"github.com/junaidmd0980/swoop/internal/ui"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	err := run(ctx)
	cancelled := ctx.Err() != nil
	stop()

	if err == nil {
		if cancelled {
			fmt.Fprintln(os.Stderr, "\nStopped.")
		}
		return
	}

	ui.EndLine() // finish a half-drawn progress bar before printing anything else
	if cancelled || errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "Cancelled.")
		os.Exit(130)
	}
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}

func run(ctx context.Context) error {
	mode := flag.String("mode", "", "mode to run: 'receive' or 'send'")
	port := flag.Int("port", 8443, "port to listen on (receive mode)")
	outDir := flag.String("out", ".", "directory to save incoming files (receive mode)")
	filePath := flag.String("file", "", "path to a file or folder to send (send mode; you can also list paths at the end)")
	addr := flag.String("addr", "", "manual receiver address host:port (skips mDNS discovery)")
	fp := flag.String("fp", "", "manual receiver SHA-256 certificate fingerprint (required with -addr)")
	timeout := flag.Duration("timeout", 5*time.Second, "mDNS discovery timeout (send mode)")
	keepOpen := flag.Bool("keep-open", false, "receive mode: keep listening after a transfer completes")
	flag.Parse()

	paths := flag.Args()
	if *filePath != "" {
		paths = append(paths, *filePath)
	}

	switch *mode {
	case "receive":
		return runReceive(ctx, *port, *outDir, *keepOpen)
	case "send":
		return runSend(ctx, paths, *addr, *fp, *timeout)
	default:
		flag.Usage()
		return errors.New("must specify -mode=receive or -mode=send")
	}
}

func runReceive(parent context.Context, port int, outDir string, keepOpen bool) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	if err := os.MkdirAll(outDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	cert, fingerprint, err := crypto.GenerateEphemeralCert()
	if err != nil {
		return fmt.Errorf("generate ephemeral cert: %w", err)
	}
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}

	pin, err := crypto.GeneratePIN()
	if err != nil {
		return fmt.Errorf("generate PIN: %w", err)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("cannot listen on port %d (is another Swoop already running?): %w", port, err)
	}
	defer ln.Close()

	fmt.Printf("Swoop receiver ready on port %d\n", port)
	fmt.Printf("  Fingerprint: %s\n", fingerprint)
	fmt.Printf("  PIN:         %s\n", pin)
	for _, ip := range discovery.LocalIPv4s() {
		fmt.Printf("  Manual:      swoop -mode=send -addr=%s:%d -fp=%s <files or folders>\n", ip, port, fingerprint)
	}
	fmt.Println()

	shutdownMDNS, err := discovery.Advertise(port, fingerprint)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: mDNS disabled (%v); use -addr and -fp to connect\n", err)
	} else {
		defer shutdownMDNS()
	}

	receiver := transfer.NewReceiver(outDir, pin, ui.ConfirmIncoming)

	receiver.OnSaved = func(names string, total int64) {
		fmt.Printf("\n[OK] Received and verified: %s (%s total)\n", names, ui.FormatBytes(total))
		if keepOpen {
			fmt.Println("Waiting for the next transfer... (Ctrl+C to quit)")
			return
		}
		fmt.Println("Done. Exiting.")
		cancel()
	}
	receiver.OnProgress = ui.PrintProgress
	receiver.OnFailed = func(reason string) {
		ui.EndLine()
		fmt.Printf("\n[FAILED] Transfer failed: %s\n", reason)
		fmt.Println("Still waiting for a transfer... (Ctrl+C to quit)")
	}

	return receiver.Serve(ctx, ln, tlsCfg)
}

func runSend(ctx context.Context, paths []string, addr, fp string, timeout time.Duration) error {
	// Check everything that can be checked BEFORE scanning or asking for a PIN.
	if len(paths) == 0 {
		return errors.New("nothing to send: pass files or folders, e.g. swoop -mode=send C:\\Photos notes.txt")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("cannot read %q: %w", p, err)
		}
	}

	var peer protocol.Peer

	if addr != "" {
		fp = strings.ToLower(strings.TrimSpace(fp))
		if fp == "" {
			return errors.New("-fp is required when using -addr")
		}
		if b, err := hex.DecodeString(fp); err != nil || len(b) != 32 {
			return errors.New("-fp must be the 64-character fingerprint shown by the receiver")
		}
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return fmt.Errorf("invalid -addr %q (expected host:port): %w", addr, err)
		}
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("invalid port in -addr %q", addr)
		}
		peer = protocol.Peer{
			Name:        host,
			IP:          host,
			Port:        p,
			FingerPrint: fp,
		}
	} else {
		fmt.Printf("Scanning for peers (%s)...\n", timeout)
		peers, err := discovery.DiscoverPeers(timeout)
		if err != nil {
			return fmt.Errorf("discover peers: %w", err)
		}
		if len(peers) == 0 {
			return errors.New("no peers found; check that both devices are on the same Wi-Fi, " +
				"the firewall allows swoop (UDP 5353, TCP 8443), then retry or use -addr and -fp")
		}

		chosen, err := ui.ChoosePeer(peers)
		if err != nil {
			return err
		}
		peer = chosen
	}

	pin, err := ui.AskPIN()
	if err != nil {
		return err
	}

	client := crypto.NewPinnedHTTPClient(peer.FingerPrint)

	fmt.Printf("Sending %d item(s) to %s (%s:%d)...\n", len(paths), peer.Name, peer.IP, peer.Port)
	if err := transfer.Send(ctx, client, peer, pin, paths, ui.PrintProgress); err != nil {
		return err
	}

	fmt.Println("Transfer complete!")
	return nil
}
