package ui

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/junaidmd0980/swoop/internal/protocol"
)

var stdinReader = bufio.NewReader(os.Stdin)

// ConfirmIncoming prints incoming transfer details and prompts y/N.
func ConfirmIncoming(offer protocol.TransferOffer, from string) bool {
	fmt.Printf("\nIncoming transfer from %s:\n", from)
	fmt.Printf("  File:   %s\n", offer.Filename)
	fmt.Printf("  Size:   %s (%d bytes)\n", formatBytes(offer.Size), offer.Size)
	fmt.Printf("  SHA256: %s\n", offer.SHA256)
	fmt.Print("Accept transfer? [y/N]: ")

	line, err := stdinReader.ReadString('\n')
	if err != nil {
		return false
	}

	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

// ChoosePeer displays a numbered menu of discovered peers and returns the selected peer.
func ChoosePeer(peers []protocol.Peer) (protocol.Peer, error) {
	if len(peers) == 0 {
		return protocol.Peer{}, errors.New("no peers available")
	}

	fmt.Println("\nAvailable peers:")
	for i, p := range peers {
		fpPreview := p.FingerPrint
		if len(fpPreview) > 12 {
			fpPreview = fpPreview[:12] + "..."
		}
		fmt.Printf("  [%d] %s (%s:%d) [fp: %s]\n", i+1, p.Name, p.IP, p.Port, fpPreview)
	}

	fmt.Printf("Select a peer [1-%d]: ", len(peers))
	line, err := stdinReader.ReadString('\n')
	if err != nil {
		return protocol.Peer{}, fmt.Errorf("read selection: %w", err)
	}

	choice, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || choice < 1 || choice > len(peers) {
		return protocol.Peer{}, fmt.Errorf("invalid selection: must be between 1 and %d", len(peers))
	}

	return peers[choice-1], nil
}

// AskPIN prompts for and reads a PIN line from stdin.
func AskPIN() (string, error) {
	fmt.Print("Enter 6-digit PIN: ")
	line, err := stdinReader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read PIN: %w", err)
	}

	pin := strings.TrimSpace(line)
	if pin == "" {
		return "", errors.New("PIN cannot be empty")
	}
	return pin, nil
}

// PrintProgress uses "\r" to redraw a single-line progress indicator.
func PrintProgress(done, total int64) {
	if total <= 0 {
		fmt.Printf("\rTransferred: %s", formatBytes(done))
		return
	}

	pct := float64(done) / float64(total) * 100
	if pct > 100 {
		pct = 100
	}

	const barWidth = 30
	filled := int(pct / 100 * barWidth)
	if filled > barWidth {
		filled = barWidth
	}
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", barWidth-filled)

	fmt.Printf("\r[%s] %5.1f%% (%s / %s)", bar, pct, formatBytes(done), formatBytes(total))
	if done >= total {
		fmt.Println() // Move to next line once complete
	}
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
