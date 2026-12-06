package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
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
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	mode := flag.String("mode", "", "mode to run: 'receive' or 'send'")
	port := flag.Int("port", 8443, "port to listen on (receive mode)")
	outDir := flag.String("out", ".", "directory to save incoming files (receive mode)")
	filePath := flag.String("file", "", "path to file to send (send mode)")
	addr := flag.String("addr", "", "manual receiver address host:port (skips mDNS discovery)")
	fp := flag.String("fp", "", "manual receiver SHA-256 certificate fingerprint (required with -addr)")
	timeout := flag.Duration("timeout", 5*time.Second, "mDNS discovery timeout (send mode)")
	keepOpen := flag.Bool("keep-open", false, "receive mode: keep listening after a transfer completes")
	flag.Parse()

	switch *mode {
	case "receive":
		return runReceive(ctx, *port, *outDir, *keepOpen)
	case "send":
		return runSend(ctx, *filePath, *addr, *fp, *timeout)
	default:
		flag.Usage()
		return errors.New("must specify -mode=receive or -mode=send")
	}
}

func runReceive(ctx context.Context, port int, outDir string, keepOpen bool) error {
	ctx, cancel := context.WithCancel(ctx)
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

	fmt.Printf("Swoop receiver ready on port %d\n", port)
	fmt.Printf("  Fingerprint: %s\n", fingerprint)
	fmt.Printf("  PIN:         %s\n", pin)
	for _, ip := range discovery.LocalIPv4s() {
		fmt.Printf("  Manual:      swoop -mode=send -file=<path> -addr=%s:%d -fp=%s\n", ip, port, fingerprint)
	}
	fmt.Println()

	shutdownMDNS, err := discovery.Advertise(port, fingerprint)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: mDNS disabled (%v); use -addr/-fp to connect\n", err)
	} else {
		defer shutdownMDNS()
	}

	receiver := transfer.NewReceiver(outDir, pin, ui.ConfirmIncoming)

	receiver.OnSaved = func(path string, size int64) {
		fmt.Printf("\n[OK] Received and verified: %s (%s)\n", path, ui.FormatBytes(size))
		if keepOpen {
			fmt.Println("Waiting for the next transfer... (Ctrl+C to quit)")
			return
		}
		fmt.Println("Done. Exiting.")
		cancel()
	}
	receiver.OnFailed = func(reason string) {
		fmt.Printf("\n[FAILED] Transfer failed: %s\n", reason)
	}

	return receiver.Serve(ctx, port, tlsCfg)
}

func runSend(ctx context.Context, filePath, addr, fp string, timeout time.Duration) error {
	if filePath == "" {
		return errors.New("must specify -file in send mode")
	}

	var peer protocol.Peer

	if addr != "" {
		if fp == "" {
			return errors.New("-fp is required when using -addr")
		}
		host, portStr, err := net.SplitHostPort(addr)
		if err != nil {
			return fmt.Errorf("invalid -addr %q (expected host:port): %w", addr, err)
		}
		p, err := strconv.Atoi(portStr)
		if err != nil {
			return fmt.Errorf("invalid port in -addr: %w", err)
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

	fmt.Printf("Sending %s to %s (%s:%d)...\n", filePath, peer.Name, peer.IP, peer.Port)
	if err := transfer.Send(ctx, client, peer, pin, filePath, ui.PrintProgress); err != nil {
		return err
	}

	fmt.Println("Transfer complete!")
	return nil
}
