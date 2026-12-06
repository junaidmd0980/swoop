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
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

type ConsentFunc func(offer protocol.TransferOffer, remoteAddr string) bool

type pending struct {
	offer   protocol.TransferOffer
	expires time.Time
}

type Receiver struct {
	outDir   string
	pin      string
	consent  ConsentFunc
	limiter  *RateLimiter
	OnSaved  func(path string, size int64)
	OnFailed func(reason string)

	mu     sync.Mutex
	tokens map[string]pending
}

func NewReceiver(outDir, pin string, consent ConsentFunc) *Receiver {
	return &Receiver{
		outDir:  outDir,
		pin:     pin,
		consent: consent,
		limiter: NewRateLimiter(5, time.Minute),
		tokens:  make(map[string]pending),
	}
}

func (r *Receiver) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /offer", r.handleOffer)
	mux.HandleFunc("POST /upload", r.handleUpload)
	return mux
}

func (r *Receiver) fail(w http.ResponseWriter, msg string, code int) {
	http.Error(w, msg, code)
	if r.OnFailed != nil {
		r.OnFailed(msg)
	}
}

func (r *Receiver) handleOffer(w http.ResponseWriter, req *http.Request) {
	ip := ExtractIP(req.RemoteAddr)
	if !r.limiter.Allow(ip) {
		writeJSON(w, http.StatusTooManyRequests, protocol.OfferResponse{
			Error: "too many attempts",
		})
		return
	}

	req.Body = http.MaxBytesReader(w, req.Body, 1<<20)
	var offer protocol.TransferOffer
	decoder := json.NewDecoder(req.Body)
	err := decoder.Decode(&offer)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{
			Error: "invalid JSON",
		})
		return
	}

	if req.TLS == nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{
			Error: "TLS required",
		})
		return
	}
	ekm, err := req.TLS.ExportKeyingMaterial("file-transfer-pin", nil, 32)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.OfferResponse{
			Error: "failed to export keying material",
		})
		return
	}

	if !crypto.VerifyProof(r.pin, ekm, offer, offer.Proof) {
		r.limiter.RecordFailure(ip)
		fmt.Printf("\n[WARN] Rejected offer from %s: invalid PIN\n", req.RemoteAddr)
		writeJSON(w, http.StatusUnauthorized, protocol.OfferResponse{
			Error: "invalid PIN",
		})
		return
	}

	cleanName, err := SanitizeFilename(offer.Filename)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{
			Error: err.Error(),
		})
		return
	}
	offer.Filename = cleanName

	if offer.Size < 0 {
		writeJSON(w, http.StatusBadRequest, protocol.OfferResponse{
			Error: "invalid file size",
		})
		return
	}

	if r.consent != nil && !r.consent(offer, req.RemoteAddr) {
		fmt.Println("Transfer rejected.")
		writeJSON(w, http.StatusOK, protocol.OfferResponse{
			Accepted: false,
			Error:    "transfer rejected by user",
		})
		return
	}

	token, err := crypto.GenerateToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, protocol.OfferResponse{
			Error: "failed to generate token",
		})
		return
	}

	r.mu.Lock()
	now := time.Now()
	for k, v := range r.tokens {
		if now.After(v.expires) {
			delete(r.tokens, k)
		}
	}
	r.tokens[token] = pending{
		offer:   offer,
		expires: now.Add(60 * time.Second),
	}
	r.mu.Unlock()

	fmt.Println("Accepted. Receiving...")
	writeJSON(w, http.StatusOK, protocol.OfferResponse{
		Accepted: true,
		Token:    token,
	})
}

func (r *Receiver) handleUpload(w http.ResponseWriter, req *http.Request) {
	token := req.Header.Get("X-Transfer-Token")
	if token == "" {
		http.Error(w, "missing transfer token", http.StatusUnauthorized)
		return
	}

	r.mu.Lock()
	entry, ok := r.tokens[token]
	if ok {
		delete(r.tokens, token)
	}
	r.mu.Unlock()

	if !ok {
		http.Error(w, "invalid or already used token", http.StatusUnauthorized)
		return
	}

	if time.Now().After(entry.expires) {
		r.fail(w, "transfer token expired", http.StatusUnauthorized)
		return
	}

	if req.ContentLength != entry.offer.Size {
		r.fail(w, "content length mismatch", http.StatusBadRequest)
		return
	}

	req.Body = http.MaxBytesReader(w, req.Body, entry.offer.Size)

	finalPath := UniquePath(r.outDir, entry.offer.Filename)
	partPath := finalPath + ".part"

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		r.fail(w, "failed to create destination file", http.StatusInternalServerError)
		return
	}

	committed := false
	defer func() {
		if !committed {
			_ = f.Close()
			_ = os.Remove(partPath)
		}
	}()

	hasher := sha256.New()
	tee := io.TeeReader(req.Body, hasher)

	written, err := io.Copy(f, tee)
	if err != nil {
		r.fail(w, "upload stream failed", http.StatusBadRequest)
		return
	}

	if written != entry.offer.Size {
		r.fail(w, "incomplete upload", http.StatusBadRequest)
		return
	}

	actualDigest := hex.EncodeToString(hasher.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(actualDigest), []byte(entry.offer.SHA256)) != 1 {
		r.fail(w, "checksum mismatch, file discarded", http.StatusUnprocessableEntity)
		return
	}

	if err := f.Close(); err != nil {
		r.fail(w, "failed to finalize file", http.StatusInternalServerError)
		return
	}

	if err := os.Rename(partPath, finalPath); err != nil {
		r.fail(w, "failed to save file", http.StatusInternalServerError)
		return
	}
	committed = true

	w.WriteHeader(http.StatusOK)
	if r.OnSaved != nil {
		r.OnSaved(finalPath, written)
	}
}

func (r *Receiver) Serve(ctx context.Context, port int, tlsCfg *tls.Config) error {
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           r.Handler(),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
