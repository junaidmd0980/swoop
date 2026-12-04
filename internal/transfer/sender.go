package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

// Send hashes the file, posts the offer, and uploads on approval.
func Send(
	ctx context.Context,
	client *http.Client,
	peer protocol.Peer,
	pin string,
	filePath string,
	onProgress func(done, total int64),
) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("stat file: %w", err)
	}
	if info.IsDir() {
		return errors.New("cannot send a directory")
	}

	// 1. Hash the file
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return fmt.Errorf("hash file: %w", err)
	}
	digest := hex.EncodeToString(hasher.Sum(nil))

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("seek file: %w", err)
	}

	addr := net.JoinHostPort(peer.IP, fmt.Sprintf("%d", peer.Port))
	baseURL := "https://" + addr

	// 2. Establish a pinned TLS connection first so the handshake completes
	//    and ExportKeyingMaterial is safe to call.
	tlsCfg := &tls.Config{
		InsecureSkipVerify: true,
		MinVersion:         tls.VersionTLS13,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return errors.New("no peer certificates presented")
			}
			sum := sha256.Sum256(rawCerts[0])
			actualFP := hex.EncodeToString(sum[:])
			if subtle.ConstantTimeCompare([]byte(actualFP), []byte(peer.FingerPrint)) != 1 {
				return errors.New("certificate fingerprint mismatch")
			}
			return nil
		},
	}

	var dialer tls.Dialer
	dialer.Config = tlsCfg

	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("dial peer: %w", err)
	}
	tlsConn := rawConn.(*tls.Conn)

	// Handshake is complete now—extract EKM safely
	cs := tlsConn.ConnectionState()
	ekm, err := cs.ExportKeyingMaterial("file-transfer-pin", nil, 32)
	if err != nil {
		_ = tlsConn.Close()
		return fmt.Errorf("export keying material: %w", err)
	}

	// Reuse this exact established TLS connection for the /offer request
	usedInitialConn := false
	pinnedClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: tlsCfg,
			DialTLSContext: func(ctx context.Context, network, address string) (net.Conn, error) {
				if !usedInitialConn {
					usedInitialConn = true
					return tlsConn, nil
				}
				return dialer.DialContext(ctx, network, address)
			},
		},
	}

	// 3. Build and send POST /offer with EKM-bound PIN proof
	offer := protocol.TransferOffer{
		Filename: filepath.Base(filePath),
		Size:     info.Size(),
		SHA256:   digest,
	}
	offer.Proof = crypto.ComputeProof(pin, ekm, offer)

	bodyBytes, err := json.Marshal(offer)
	if err != nil {
		return fmt.Errorf("marshal offer: %w", err)
	}

	offerReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/offer", bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("build offer request: %w", err)
	}
	offerReq.Header.Set("Content-Type", "application/json")

	offerResp, err := pinnedClient.Do(offerReq)
	if err != nil {
		return fmt.Errorf("send offer: %w", err)
	}
	defer offerResp.Body.Close()

	var approval protocol.OfferResponse
	if err := json.NewDecoder(offerResp.Body).Decode(&approval); err != nil {
		return fmt.Errorf("decode offer response: %w", err)
	}

	if offerResp.StatusCode != http.StatusOK || !approval.Accepted {
		if approval.Error != "" {
			return fmt.Errorf("offer rejected: %s", approval.Error)
		}
		return fmt.Errorf("offer rejected (status %d)", offerResp.StatusCode)
	}

	// 4. POST /upload with ProgressReader and explicit ContentLength
	progressBody := NewProgressReader(f, info.Size(), onProgress)
	uploadReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/upload", progressBody)
	if err != nil {
		return fmt.Errorf("build upload request: %w", err)
	}
	uploadReq.Header.Set("X-Transfer-Token", approval.Token)
	uploadReq.Header.Set("Content-Type", "application/octet-stream")
	uploadReq.ContentLength = info.Size()

	uploadResp, err := pinnedClient.Do(uploadReq)
	if err != nil {
		return fmt.Errorf("upload file: %w", err)
	}
	defer uploadResp.Body.Close()

	if uploadResp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(uploadResp.Body, 4096))
		return fmt.Errorf("upload failed (status %d): %s", uploadResp.StatusCode, string(msg))
	}

	return nil
}
