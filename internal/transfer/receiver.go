package transfer

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

const CancelledByReceiver = "cancelled by receiver"

type ConsentFunc func(offer protocol.TransferOffer, remoteAddr string) bool

type session struct {
	offer     protocol.TransferOffer
	staging   string
	finalTop  map[string]string
	expires   time.Time
	done      []bool
	busy      []bool
	remaining int
	total     int64
	doneBytes int64
	cancel    context.CancelFunc
	cancelled bool
}

type Receiver struct {
	outDir  string
	pin     string
	consent ConsentFunc
	limiter *RateLimiter

	DeviceName string

	OnSaved    func(names string, total int64)
	OnFailed   func(reason string)
	OnProgress func(protocol.Progress)
	OnLog      func(string)

	mu         sync.Mutex
	tokens     map[string]*session
	tombstones map[string]time.Time
}

func NewReceiver(outDir, pin string, consent ConsentFunc) *Receiver {
	return &Receiver{
		outDir:     outDir,
		pin:        pin,
		consent:    consent,
		limiter:    NewRateLimiter(5, time.Minute),
		tokens:     make(map[string]*session),
		tombstones: make(map[string]time.Time),
	}
}

func (r *Receiver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /offer", r.handleOffer)
	mux.HandleFunc("POST /upload", r.handleUpload)
	return mux
}

func (r *Receiver) logf(format string, a ...any) {
	if r.OnLog != nil {
		r.OnLog(fmt.Sprintf(format, a...))
	}
}

// fail sends an HTTP error and tells the caller the transfer failed.
func (r *Receiver) fail(w http.ResponseWriter, msg string, code int) {
	http.Error(w, msg, code)
	if r.OnFailed != nil {
		r.OnFailed(msg)
	}
}

func (r *Receiver) abort(w http.ResponseWriter, token, msg string, code int) {
	r.mu.Lock()
	s, ok := r.tokens[token]
	delete(r.tokens, token)
	r.mu.Unlock()
	if ok {
		_ = os.RemoveAll(s.staging)
	}
	r.fail(w, msg, code)
}

func (r *Receiver) finalize(s *session) (string, error) {
	var names []string
	for top, final := range s.finalTop {
		if err := os.Rename(filepath.Join(s.staging, top), final); err != nil {
			return "", err
		}
		names = append(names, filepath.Base(final))
	}
	_ = os.Remove(s.staging)
	return strings.Join(names, ", "), nil
}

func (r *Receiver) CancelActive() bool {
	r.mu.Lock()
	found := false
	var idle []*session
	for token, s := range r.tokens {
		found = true
		r.tombstones[token] = time.Now().Add(2 * time.Minute)
		if s.cancel != nil {
			s.cancelled = true
			s.cancel()
		} else {
			idle = append(idle, s)
			delete(r.tokens, token)
		}
	}
	r.mu.Unlock()

	for _, s := range idle {
		_ = os.RemoveAll(s.staging)
	}
	if len(idle) > 0 && r.OnFailed != nil {
		r.OnFailed(CancelledByReceiver)
	}
	return found
}

func (r *Receiver) handleOffer(w http.ResponseWriter, req *http.Request) {
	ip := ExtractIP(req.RemoteAddr)
	if !r.limiter.Allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, protocol.OfferResponse{Error: "too many attempts"})
		return
	}

	req.Body = http.MaxBytesReader(w, req.Body, 16<<20)
	var offer protocol.TransferOffer
	if err := json.NewDecoder(req.Body).Decode(&offer); err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{Error: "invalid JSON"})
		return
	}

	if req.TLS == nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{Error: "TLS required"})
		return
	}
	ekm, err := req.TLS.ExportKeyingMaterial("file-transfer-pin", nil, 32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.OfferResponse{Error: "failed to export keying material"})
		return
	}

	if !crypto.VerifyProof(r.pin, ekm, offer, offer.Proof) {
		r.limiter.RecordFailure(ip)
		r.logf("Rejected offer from %s: wrong PIN", req.RemoteAddr)
		writeJSON(w, http.StatusUnauthorized, protocol.OfferResponse{Error: "invalid PIN"})
		return
	}

	offer.Sender = cleanSender(offer.Sender)

	total, err := ValidateOffer(offer)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{Error: err.Error()})
		return
	}

	if r.consent != nil && !r.consent(offer, req.RemoteAddr) {
		r.logf("Transfer declined")
		writeJSON(w, http.StatusOK, protocol.OfferResponse{
			Accepted: false,
			Error:    "transfer rejected by user",
			Name:     r.DeviceName,
		})
		return
	}

	staging, err := os.MkdirTemp(r.outDir, ".swoop-")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.OfferResponse{Error: "cannot create temp folder"})
		return
	}

	finalTop := map[string]string{}
	for _, f := range offer.Files {
		top := strings.Split(f.Path, "/")[0]
		if _, ok := finalTop[top]; !ok {
			finalTop[top] = UniquePath(r.outDir, top)
		}
	}

	token, err := crypto.GenerateToken()
	if err != nil {
		_ = os.RemoveAll(staging)
		writeJSON(w, http.StatusInternalServerError, protocol.OfferResponse{Error: "failed to generate token"})
		return
	}

	r.mu.Lock()
	now := time.Now()
	for k, v := range r.tokens {
		if now.After(v.expires) && v.cancel == nil {
			_ = os.RemoveAll(v.staging)
			delete(r.tokens, k)
		}
	}
	for k, until := range r.tombstones {
		if now.After(until) {
			delete(r.tombstones, k)
		}
	}
	r.tokens[token] = &session{
		offer:     offer,
		staging:   staging,
		finalTop:  finalTop,
		expires:   now.Add(60 * time.Second),
		done:      make([]bool, len(offer.Files)),
		busy:      make([]bool, len(offer.Files)),
		remaining: len(offer.Files),
		total:     total,
	}
	r.mu.Unlock()

	r.logf("Accepted, receiving...")
	writeJSON(w, http.StatusOK, protocol.OfferResponse{Accepted: true, Token: token, Name: r.DeviceName})
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func (r *Receiver) handleUpload(w http.ResponseWriter, req *http.Request) {
	token := req.Header.Get("X-Transfer-Token")
	i, convErr := strconv.Atoi(req.URL.Query().Get("i"))

	r.mu.Lock()
	s, ok := r.tokens[token]
	if !ok || s.cancelled {
		_, dead := r.tombstones[token]
		r.mu.Unlock()
		if dead {
			http.Error(w, "the receiver cancelled this transfer", http.StatusConflict)
		} else {
			http.Error(w, "invalid, expired or repeated upload", http.StatusUnauthorized)
		}
		return
	}
	valid := time.Now().Before(s.expires) && convErr == nil &&
		i >= 0 && i < len(s.offer.Files) && !s.done[i] && !s.busy[i]
	var (
		before int64
		ctx    context.Context
		cancel context.CancelFunc
	)
	if valid {
		s.busy[i] = true
		before = s.doneBytes
		ctx, cancel = context.WithCancel(context.Background())
		s.cancel = cancel
	}
	r.mu.Unlock()
	if !valid {
		http.Error(w, "invalid, expired or repeated upload", http.StatusUnauthorized)
		return
	}

	finished := make(chan struct{})
	defer func() {
		close(finished)
		r.mu.Lock()
		s.cancel = nil
		r.mu.Unlock()
		cancel()
	}()

	entry := s.offer.Files[i]
	if req.ContentLength != entry.Size {
		r.abort(w, token, "content length mismatch", http.StatusBadRequest)
		return
	}
	body := http.MaxBytesReader(w, req.Body, entry.Size)

	go func() {
		select {
		case <-ctx.Done():
			select {
			case <-finished:
			default:
				_ = body.Close()
			}
		case <-finished:
		}
	}()

	target := filepath.Join(s.staging, filepath.FromSlash(entry.Path))
	rel, err := filepath.Rel(s.staging, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		r.abort(w, token, "unsafe path", http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		r.abort(w, token, "cannot create folder", http.StatusInternalServerError)
		return
	}

	part := target + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		r.abort(w, token, "cannot create file", http.StatusInternalServerError)
		return
	}

	hasher := sha256.New()
	var src io.Reader = body
	report := func(done int64) {
		if r.OnProgress != nil {
			r.OnProgress(protocol.Progress{
				Phase: "receiving", File: entry.Path,
				Index: i + 1, Count: len(s.offer.Files),
				Done: before + done, Total: s.total,
			})
		}
	}
	if entry.Size > 0 {
		src = NewProgressReader(body, entry.Size, func(done, _ int64) { report(done) })
	} else {
		report(0)
	}

	written, err := io.Copy(f, io.TeeReader(ctxReader{ctx: ctx, r: src}, hasher))
	closeErr := f.Close()
	if err != nil || closeErr != nil || written != entry.Size {
		msg, code := "incomplete upload: "+entry.Path, http.StatusBadRequest
		if ctx.Err() != nil {
			msg, code = CancelledByReceiver, http.StatusConflict
		}
		r.abort(w, token, msg, code)
		return
	}
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(hasher.Sum(nil))), []byte(entry.SHA256)) != 1 {
		r.abort(w, token, "checksum mismatch: "+entry.Path, http.StatusUnprocessableEntity)
		return
	}
	if err := os.Rename(part, target); err != nil {
		r.abort(w, token, "cannot save file", http.StatusInternalServerError)
		return
	}

	r.mu.Lock()
	if s.cancelled {
		r.mu.Unlock()
		r.abort(w, token, CancelledByReceiver, http.StatusConflict)
		return
	}
	s.done[i] = true
	s.busy[i] = false
	s.remaining--
	s.doneBytes += entry.Size
	s.expires = time.Now().Add(60 * time.Second)
	last := s.remaining == 0
	if last {
		delete(r.tokens, token)
	}
	r.mu.Unlock()

	if !last {
		w.WriteHeader(http.StatusOK)
		return
	}

	names, err := r.finalize(s)
	if err != nil {
		_ = os.RemoveAll(s.staging)
		r.fail(w, "cannot move files into place", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	if r.OnSaved != nil {
		r.OnSaved(names, s.total)
	}
}

func (r *Receiver) Serve(ctx context.Context, ln net.Listener, tlsCfg *tls.Config) error {
	srv := &http.Server{
		Handler:           r.Handler(),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ServeTLS(ln, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
