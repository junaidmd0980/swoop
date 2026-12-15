package app

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/discovery"
	"github.com/junaidmd0980/swoop/internal/protocol"
	"github.com/junaidmd0980/swoop/internal/transfer"
)

type Emitter func(event string, data any)

type ReceiveInfo struct {
	Name        string   `json:"name"`
	PIN         string   `json:"pin"`
	Fingerprint string   `json:"fingerprint"`
	Port        int      `json:"port"`
	OutDir      string   `json:"outDir"`
	Addresses   []string `json:"addresses"`
}

type PeerView struct {
	Name        string `json:"name"`
	IP          string `json:"ip"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
}

type FileView struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type Incoming struct {
	ID    string     `json:"id"`
	Name  string     `json:"name"`
	From  string     `json:"from"`
	Count int        `json:"count"`
	Total int64      `json:"total"`
	Files []FileView `json:"files"`
}

type Progress struct {
	Phase string `json:"phase"`
	File  string `json:"file"`
	Index int    `json:"index"`
	Count int    `json:"count"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Speed int64  `json:"speed"`
}

type PreviewInfo struct {
	Count int   `json:"count"`
	Total int64 `json:"total"`
}

type Config struct {
	OutDir     string `json:"outDir"`
	DeviceName string `json:"deviceName"`
}

type Diagnosis struct {
	Adapters []string   `json:"adapters"`
	Peers    []PeerView `json:"peers"`
	Hints    []string   `json:"hints"`
}

type Service struct {
	mu         sync.Mutex
	emit       Emitter
	recvCancel context.CancelFunc
	sendCancel context.CancelFunc
	pending    map[string]chan bool
	rec        *transfer.Receiver
	lastIn     Incoming

	lastEmit  time.Time
	startedAt time.Time
	startDone int64
	lastPhase string
	lastDone  int64
	lastSeen  time.Time
}

func New() *Service {
	s := &Service{emit: func(string, any) {}, pending: map[string]chan bool{}}
	transfer.DeviceName = s.LoadConfig().DeviceName
	return s
}

func (s *Service) SetEmitter(e Emitter) { s.emit = e }

func (s *Service) StartReceiving(outDir string) (ReceiveInfo, error) {
	s.mu.Lock()
	if s.recvCancel != nil {
		s.mu.Unlock()
		return ReceiveInfo{}, errors.New("already receiving")
	}
	s.mu.Unlock()

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return ReceiveInfo{}, fmt.Errorf("create folder: %w", err)
	}
	name := s.LoadConfig().DeviceName

	cert, fp, err := crypto.GenerateEphemeralCert()
	if err != nil {
		return ReceiveInfo{}, err
	}
	pin, err := crypto.GeneratePIN()
	if err != nil {
		return ReceiveInfo{}, err
	}

	ln, err := net.Listen("tcp", ":8443")
	if err != nil {
		ln, err = net.Listen("tcp", ":0")
		if err != nil {
			return ReceiveInfo{}, fmt.Errorf("cannot listen: %w", err)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port

	tlsCfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	ctx, cancel := context.WithCancel(context.Background())

	stopMDNS, merr := discovery.Advertise(name, port, fp)
	if merr != nil {
		s.emit("log", "mDNS disabled: "+merr.Error())
	}

	rec := transfer.NewReceiver(outDir, pin, s.consent(ctx))
	rec.DeviceName = name
	rec.OnProgress = s.progress
	rec.OnLog = func(m string) { s.emit("log", m) }
	rec.OnFailed = func(r string) {
		s.mu.Lock()
		in := s.lastIn
		s.mu.Unlock()
		cancelled := r == transfer.CancelledByReceiver
		msg := r
		if cancelled {
			msg = "Cancelled by you"
		}
		s.addHistory(HistoryItem{
			Direction: "received", Peer: in.Name, Addr: in.From, Files: in.Count, Bytes: in.Total,
			OK: false, Error: msg, Folder: outDir,
		})
		if cancelled {
			s.emit("cancelled", nil)
			return
		}
		s.emit("failed", r)
	}
	rec.OnSaved = func(names string, total int64) {
		s.mu.Lock()
		in := s.lastIn
		s.mu.Unlock()
		s.addHistory(HistoryItem{
			Direction: "received", Peer: in.Name, Addr: in.From, Names: names,
			List: firstN(strings.Split(names, ", "), 50), Files: in.Count, Bytes: total,
			OK: true, Folder: outDir,
		})
		s.emit("saved", map[string]any{"names": names, "total": total})
	}

	s.mu.Lock()
	s.recvCancel = cancel
	s.rec = rec
	s.mu.Unlock()

	go func() {
		err := rec.Serve(ctx, ln, tlsCfg)
		if stopMDNS != nil {
			stopMDNS()
		}
		s.mu.Lock()
		s.recvCancel = nil
		s.rec = nil
		s.mu.Unlock()
		reason := ""
		if err != nil {
			reason = err.Error()
		}
		s.emit("receive-stopped", reason)
	}()

	var addrs []string
	for _, ip := range discovery.LocalIPv4s() {
		addrs = append(addrs, fmt.Sprintf("%s:%d", ip, port))
	}
	return ReceiveInfo{Name: name, PIN: pin, Fingerprint: fp, Port: port, OutDir: outDir, Addresses: addrs}, nil
}

func (s *Service) StopReceiving() {
	s.mu.Lock()
	c := s.recvCancel
	s.mu.Unlock()
	if c != nil {
		c()
	}
}

func (s *Service) CancelIncoming() {
	s.mu.Lock()
	rec := s.rec
	s.mu.Unlock()
	if rec != nil {
		rec.CancelActive()
	}
}

func (s *Service) consent(ctx context.Context) transfer.ConsentFunc {
	return func(offer protocol.TransferOffer, from string) bool {
		id, err := crypto.GenerateToken()
		if err != nil {
			return false
		}
		ch := make(chan bool, 1)
		s.mu.Lock()
		s.pending[id] = ch
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.pending, id)
			s.mu.Unlock()
		}()

		host, _, splitErr := net.SplitHostPort(from)
		if splitErr != nil {
			host = from
		}
		name := strings.TrimSpace(offer.Sender)
		if name == "" {
			name = "Unknown PC"
		}
		in := Incoming{ID: id, Name: name, From: host, Count: len(offer.Files)}
		for i, f := range offer.Files {
			in.Total += f.Size
			if i < 50 {
				in.Files = append(in.Files, FileView{Path: f.Path, Size: f.Size})
			}
		}
		s.emit("incoming", in)

		select {
		case ok := <-ch:
			if ok {
				s.mu.Lock()
				s.lastIn = in
				s.mu.Unlock()
			}
			return ok
		case <-time.After(2 * time.Minute):
			s.emit("incoming-expired", id)
			return false
		case <-ctx.Done():
			return false
		}
	}
}

func (s *Service) RespondToOffer(id string, accept bool) {
	s.mu.Lock()
	ch := s.pending[id]
	s.mu.Unlock()
	if ch != nil {
		select {
		case ch <- accept:
		default:
		}
	}
}

func (s *Service) FindPeers() ([]PeerView, error) {
	peers, err := discovery.DiscoverPeers(3 * time.Second)
	if err != nil {
		return nil, err
	}
	out := []PeerView{}
	for _, p := range peers {
		out = append(out, PeerView{Name: p.Name, IP: p.IP, Port: p.Port, Fingerprint: p.FingerPrint})
	}
	return out, nil
}

func (s *Service) Preview(paths []string) (PreviewInfo, error) {
	n, total, err := transfer.Preview(paths)
	return PreviewInfo{Count: n, Total: total}, err
}

func (s *Service) Send(ip string, port int, fingerprint, pin string, paths []string, peerName string) error {
	fingerprint = strings.ToLower(strings.TrimSpace(fingerprint))
	if b, err := hex.DecodeString(fingerprint); err != nil || len(b) != 32 {
		return errors.New("the fingerprint must be 64 hex characters")
	}
	if port < 1 || port > 65535 {
		return errors.New("invalid port")
	}
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return errors.New("enter the PIN shown on the receiver")
	}

	count, total, _ := transfer.Preview(paths)
	var names []string
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	label := cleanName(peerName)
	if label == "" {
		label = ip
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.sendCancel != nil {
		s.mu.Unlock()
		cancel()
		return errors.New("a transfer is already running")
	}
	s.sendCancel = cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		s.sendCancel = nil
		s.mu.Unlock()
	}()

	peer := protocol.Peer{Name: ip, IP: ip, Port: port, FingerPrint: fingerprint}
	var res transfer.SendResult
	err := transfer.Send(ctx, crypto.NewPinnedHTTPClient(fingerprint), peer, pin, paths, s.progress, &res)

	if n := cleanName(res.ReceiverName); n != "" {
		label = n
	}
	item := HistoryItem{
		Direction: "sent", Peer: label, Addr: ip, Names: summarize(names), List: firstN(names, 50),
		Files: count, Bytes: total,
	}
	if err != nil {
		cancelled := ctx.Err() != nil
		item.Error = err.Error()
		if cancelled {
			item.Error = "Cancelled"
		}
		s.addHistory(item)
		if cancelled {
			return errors.New("cancelled")
		}
		return err
	}
	item.OK = true
	s.addHistory(item)
	s.emit("sent", nil)
	return nil
}

func (s *Service) Cancel() {
	s.mu.Lock()
	c := s.sendCancel
	s.mu.Unlock()
	if c != nil {
		c()
	}
}

func (s *Service) progress(p protocol.Progress) {
	s.mu.Lock()
	now := time.Now()

	if s.startedAt.IsZero() || p.Phase != s.lastPhase || p.Done < s.lastDone ||
		now.Sub(s.lastSeen) > 3*time.Second {
		s.startedAt = now
		s.startDone = p.Done
	}
	s.lastPhase, s.lastDone, s.lastSeen = p.Phase, p.Done, now

	last := p.Index == p.Count && p.Done >= p.Total
	if !last && now.Sub(s.lastEmit) < 100*time.Millisecond {
		s.mu.Unlock()
		return
	}
	s.lastEmit = now

	var speed int64
	if secs := now.Sub(s.startedAt).Seconds(); secs > 0.3 {
		speed = int64(float64(p.Done-s.startDone) / secs)
	}
	s.mu.Unlock()

	s.emit("progress", Progress{Phase: p.Phase, File: p.File, Index: p.Index, Count: p.Count,
		Done: p.Done, Total: p.Total, Speed: speed})
}

func (s *Service) DiagnoseNetwork() Diagnosis {
	d := Diagnosis{
		Adapters: append([]string{}, discovery.Adapters()...),
		Peers:    []PeerView{},
		Hints:    []string{},
	}
	if len(d.Adapters) == 0 {
		d.Hints = append(d.Hints, "No active network connection was found. Connect to Wi-Fi or Ethernet.")
	}
	peers, err := s.FindPeers()
	if err != nil {
		d.Hints = append(d.Hints, "The search failed: "+err.Error())
	}
	if peers != nil {
		d.Peers = peers
	}
	if len(d.Adapters) > 0 && len(d.Peers) == 0 {
		d.Hints = append(d.Hints,
			"On the other PC, open Swoop and start receiving.",
			"Both PCs must be on the same Wi-Fi or network, set to Private in Windows.",
			"Allow Swoop through Windows Firewall on both PCs.",
			"Guest and public Wi-Fi often blocks PCs from talking to each other. Try a phone hotspot.",
			"You can still connect with Enter address on the Send tab.")
	}
	return d
}

func configFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Swoop", "config.json")
}

func defaultOutDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "received"
	}
	return filepath.Join(home, "Downloads", "Swoop")
}

func defaultDeviceName() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "My PC"
	}
	return h
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 40 {
		s = strings.TrimSpace(string(r[:40]))
	}
	return s
}

func (s *Service) LoadConfig() Config {
	cfg := Config{OutDir: defaultOutDir(), DeviceName: defaultDeviceName()}
	if p := configFile(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_ = json.Unmarshal(b, &cfg)
		}
	}
	if cfg.OutDir == "" {
		cfg.OutDir = defaultOutDir()
	}
	cfg.DeviceName = cleanName(cfg.DeviceName)
	if cfg.DeviceName == "" {
		cfg.DeviceName = defaultDeviceName()
	}
	return cfg
}

func (s *Service) SaveConfig(cfg Config) error {
	p := configFile()
	if p == "" {
		return errors.New("no config folder available")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(p, b, 0o644)
}

func (s *Service) SaveSettings(cfg Config) (Config, error) {
	cfg.DeviceName = cleanName(cfg.DeviceName)
	if cfg.DeviceName == "" {
		return cfg, errors.New("enter a device name")
	}
	cfg.OutDir = strings.TrimSpace(cfg.OutDir)
	if cfg.OutDir == "" {
		return cfg, errors.New("choose a save folder")
	}
	if err := os.MkdirAll(cfg.OutDir, 0o755); err != nil {
		return cfg, fmt.Errorf("cannot use that folder: %w", err)
	}
	if err := s.SaveConfig(cfg); err != nil {
		return cfg, err
	}
	transfer.DeviceName = cfg.DeviceName
	return cfg, nil
}
