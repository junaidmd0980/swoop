package transfer

import (
	"bytes"
	"context"
	"crypto/sha256"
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

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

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

	baseURL := "https://" + net.JoinHostPort(peer.IP, fmt.Sprintf("%d", peer.Port))

	var ekm []byte
	if transport, ok := client.Transport.(*http.Transport); ok && transport.TLSClientConfig != nil {
		clonedTransport := transport.Clone()
		origVerify := clonedTransport.TLSClientConfig.VerifyPeerCertificate
		clonedTransport.TLSClientConfig.VerifyPeerCertificate = nil

		clonedTransport.TLSClientConfig.VerifyConnection = func(cs tls.ConnectionState) error {
			if origVerify != nil {
				rawCerts := make([][]byte, len(cs.PeerCertificates))
				for i, c := range cs.PeerCertificates {
					rawCerts[i] = c.Raw
				}
				if err := origVerify(rawCerts, nil); err != nil {
					return err
				}
			}
			var err error
			ekm, err = cs.ExportKeyingMaterial("file-transfer-pin", nil, 32)
			return err
		}
		client = &http.Client{
			Transport: clonedTransport,
			Timeout:   client.Timeout,
		}
	}

	offer := protocol.TransferOffer{
		Filename: filepath.Base(filePath),
		Size:     info.Size(),
		SHA256:   digest,
	}

	client.Transport = &proofRoundTripper{
		base:  client.Transport,
		pin:   pin,
		offer: &offer,
		ekm:   &ekm,
	}

	offerReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/offer", nil)
	if err != nil {
		return fmt.Errorf("build offer request: %w", err)
	}
	offerReq.Header.Set("Content-Type", "application/json")

	offerResp, err := client.Do(offerReq)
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

	progressBody := NewProgressReader(f, info.Size(), onProgress)
	uploadReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/upload", progressBody)
	if err != nil {
		return fmt.Errorf("build upload request: %w", err)
	}
	uploadReq.Header.Set("X-Transfer-Token", approval.Token)
	uploadReq.Header.Set("Content-Type", "application/octet-stream")
	uploadReq.ContentLength = info.Size()

	uploadResp, err := client.Do(uploadReq)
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

type proofRoundTripper struct {
	base  http.RoundTripper
	pin   string
	offer *protocol.TransferOffer
	ekm   *[]byte
}

func (rt *proofRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/offer" {
		req.Body = &lazyOfferBody{
			pin:   rt.pin,
			offer: rt.offer,
			ekm:   rt.ekm,
		}
	}
	return rt.base.RoundTrip(req)
}

type lazyOfferBody struct {
	pin    string
	offer  *protocol.TransferOffer
	ekm    *[]byte
	reader *bytes.Reader
}

func (b *lazyOfferBody) Read(p []byte) (int, error) {
	if b.reader == nil {
		b.offer.Proof = crypto.ComputeProof(b.pin, *b.ekm, *b.offer)
		raw, err := json.Marshal(b.offer)
		if err != nil {
			return 0, err
		}
		b.reader = bytes.NewReader(raw)
	}
	return b.reader.Read(p)
}

func (b *lazyOfferBody) Close() error { return nil }
