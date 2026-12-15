package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxHistory = 200

// HistoryItem is one finished (or failed) transfer.
type HistoryItem struct {
	ID        string   `json:"id"`
	Time      int64    `json:"time"`      // unix milliseconds
	Direction string   `json:"direction"` // "sent" or "received"
	Peer      string   `json:"peer"`      // the other PC's name
	Names     string   `json:"names"`     // short summary of the files
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	OK        bool     `json:"ok"`
	Error     string   `json:"error,omitempty"`
	Addr      string   `json:"addr,omitempty"`   // the other PC's IP address
	List      []string `json:"list,omitempty"`   // file names, first 50
	Folder    string   `json:"folder,omitempty"` // where received files were saved
}

var historyMu sync.Mutex

func historyFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Swoop", "history.json")
}

func readHistory() []HistoryItem {
	p := historyFile()
	if p == "" {
		return []HistoryItem{}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return []HistoryItem{}
	}
	var items []HistoryItem
	if json.Unmarshal(b, &items) != nil || items == nil {
		return []HistoryItem{}
	}
	return items
}

// writeHistory saves to a temporary file first, so a crash never leaves a broken file.
func writeHistory(items []HistoryItem) error {
	p := historyFile()
	if p == "" {
		return fmt.Errorf("no config folder available")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s *Service) addHistory(it HistoryItem) {
	now := time.Now()
	it.ID = strconv.FormatInt(now.UnixNano(), 36)
	it.Time = now.UnixMilli()

	historyMu.Lock()
	items := append([]HistoryItem{it}, readHistory()...)
	if len(items) > maxHistory {
		items = items[:maxHistory]
	}
	_ = writeHistory(items)
	historyMu.Unlock()

	s.emit("history-changed", nil)
}

// GetHistory returns the saved transfers, newest first.
func (s *Service) GetHistory() []HistoryItem {
	historyMu.Lock()
	defer historyMu.Unlock()
	return readHistory()
}

func (s *Service) ClearHistory() error {
	historyMu.Lock()
	defer historyMu.Unlock()
	return writeHistory([]HistoryItem{})
}

// firstN returns at most n items.
func firstN(items []string, n int) []string {
	if len(items) > n {
		return items[:n]
	}
	return items
}

// summarize turns a list of names into "a.txt, b.txt, c.txt and 4 more".
func summarize(names []string) string {
	switch {
	case len(names) == 0:
		return ""
	case len(names) <= 3:
		return strings.Join(names, ", ")
	default:
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
}
