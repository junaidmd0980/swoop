package ui

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/junaidmd0980/swoop/internal/protocol"
)

var stdinReader = bufio.NewReader(os.Stdin)

func ConfirmIncoming(offer protocol.TransferOffer, from string) bool {
	var total int64
	for _, f := range offer.Files {
		total += f.Size
	}
	fmt.Printf("\nIncoming transfer from %s:\n", from)
	fmt.Printf("  %d file(s), %s total\n", len(offer.Files), FormatBytes(total))
	for i, f := range offer.Files {
		if i == 10 {
			fmt.Printf("  ...and %d more\n", len(offer.Files)-10)
			break
		}
		fmt.Printf("  - %s (%s)\n", f.Path, FormatBytes(f.Size))
	}
	fmt.Print("Accept transfer? [y/N]: ")

	line, err := stdinReader.ReadString('\n')
	if err != nil {
		return false
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	return ans == "y" || ans == "yes"
}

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

var (
	lineOpen  bool
	lastDraw  time.Time
	startTime time.Time
)

func EndLine() {
	if lineOpen {
		fmt.Println()
		lineOpen = false
	}
}

func PrintProgress(p protocol.Progress) {
	if p.Phase == "hashing" {
		fmt.Printf("\rPreparing %d/%d  %-40.40s", p.Index, p.Count, p.File)
		lineOpen = true
		if p.Index == p.Count {
			EndLine()
		}
		return
	}

	finished := p.Index == p.Count && p.Done >= p.Total
	if startTime.IsZero() || p.Done == 0 && p.Index == 1 {
		startTime = time.Now()
	}
	if !finished && time.Since(lastDraw) < 100*time.Millisecond {
		return
	}
	lastDraw = time.Now()

	pct := 100.0
	if p.Total > 0 {
		pct = float64(p.Done) / float64(p.Total) * 100
	}
	if pct > 100 {
		pct = 100
	}
	const barWidth = 25
	filled := int(pct / 100 * barWidth)
	bar := strings.Repeat("=", filled) + strings.Repeat(" ", barWidth-filled)

	speed := ""
	if secs := time.Since(startTime).Seconds(); secs > 0.5 {
		speed = fmt.Sprintf(" %s/s", FormatBytes(int64(float64(p.Done)/secs)))
	}

	label := "Sending"
	if p.Phase == "receiving" {
		label = "Receiving"
	}
	fmt.Printf("\r%s [%s] %5.1f%% (%d/%d)%s  %-24.24s", label, bar, pct, p.Index, p.Count, speed, p.File)
	lineOpen = true
	if finished {
		EndLine()
	}
}

func FormatBytes(b int64) string {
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
