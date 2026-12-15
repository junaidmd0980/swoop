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
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/junaidmd0980/swoop/internal/crypto"
	"github.com/junaidmd0980/swoop/internal/protocol"
)

var DeviceName string

type sendItem struct {
	entry protocol.FileEntry
	local string
}

type SendResult struct {
	ReceiverName string
}

func buildManifest(paths []string) ([]sendItem, error) {
	var items []sendItem
	topNames := map[string]string{}

	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		base := filepath.Base(abs)
		if base == "." || base == string(filepath.Separator) || strings.HasSuffix(base, ":\\") {
			return nil, fmt.Errorf("cannot send %q (choose a file or a named folder)", p)
		}
		if prev, dup := topNames[strings.ToLower(base)]; dup {
			return nil, fmt.Errorf("two items are both named %q (%s and %s)", base, prev, abs)
		}
		topNames[strings.ToLower(base)] = abs

		info, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("%s is not a regular file", abs)
			}
			items = append(items, sendItem{protocol.FileEntry{Path: base, Size: info.Size()}, abs})
			continue
		}

		parent := filepath.Dir(abs)
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(parent, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if !d.Type().IsRegular() {
				fmt.Printf("skipping %s (not a regular file)\n", rel)
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			items = append(items, sendItem{protocol.FileEntry{Path: rel, Size: fi.Size()}, path})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	if len(items) == 0 {
		return nil, errors.New("nothing to send (no files found)")
	}
	return items, nil
}

func uploadOne(ctx context.Context, c *http.Client, base, token string, i int, it sendItem, report func(done int64)) error {
	f, err := os.Open(it.local)
	if err != nil {
		return err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil || fi.Size() != it.entry.Size {
		return fmt.Errorf("%s changed while sending", it.entry.Path)
	}

	var body io.Reader = http.NoBody
	if it.entry.Size > 0 {
		body = NewProgressReader(f, it.entry.Size, func(done, _ int64) { report(done) })
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/upload?i=%d", base, i), body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Transfer-Token", token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.ContentLength = it.entry.Size

	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", it.entry.Path, strings.TrimSpace(string(msg)))
	}
	return nil
}

func Send(
	ctx context.Context,
	client *http.Client,
	peer protocol.Peer,
	pin string,
	paths []string,
	onProgress func(protocol.Progress),
	res *SendResult,
) error {
	items, err := buildManifest(paths)
	if err != nil {
		return err
	}

	var total int64
	for i := range items {
		onProgress(protocol.Progress{
			Phase: "hashing", File: items[i].entry.Path,
			Index: i + 1, Count: len(items),
		})
		digest, size, err := crypto.HashFile(items[i].local)
		if err != nil {
			return fmt.Errorf("hash %s: %w", items[i].entry.Path, err)
		}
		if size != items[i].entry.Size {
			return fmt.Errorf("%s changed while preparing", items[i].entry.Path)
		}
		items[i].entry.SHA256 = digest
		total += size
	}

	addr := net.JoinHostPort(peer.IP, fmt.Sprintf("%d", peer.Port))
	baseURL := "https://" + addr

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
	defer tlsConn.Close()

	cs := tlsConn.ConnectionState()
	ekm, err := cs.ExportKeyingMaterial("file-transfer-pin", nil, 32)
	if err != nil {
		return fmt.Errorf("export keying material: %w", err)
	}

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
	defer pinnedClient.CloseIdleConnections()

	host := DeviceName
	if host == "" {
		host, _ = os.Hostname()
	}
	offer := protocol.TransferOffer{Version: 2, Sender: host}
	for _, it := range items {
		offer.Files = append(offer.Files, it.entry)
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
	if res != nil {
		res.ReceiverName = approval.Name
	}
	if offerResp.StatusCode != http.StatusOK || !approval.Accepted {
		if approval.Error != "" {
			return fmt.Errorf("offer rejected: %s", approval.Error)
		}
		return fmt.Errorf("offer rejected (status %d)", offerResp.StatusCode)
	}

	var sentBefore int64
	for i, it := range items {
		it, i, before := it, i, sentBefore
		report := func(done int64) {
			onProgress(protocol.Progress{
				Phase: "sending", File: it.entry.Path,
				Index: i + 1, Count: len(items),
				Done: before + done, Total: total,
			})
		}
		if it.entry.Size == 0 {
			report(0)
		}
		if err := uploadOne(ctx, pinnedClient, baseURL, approval.Token, i, it, report); err != nil {
			return fmt.Errorf("upload failed: %w", err)
		}
		sentBefore += it.entry.Size
	}
	return nil
}

func Preview(paths []string) (count int, total int64, err error) {
	items, err := buildManifest(paths)
	if err != nil {
		return 0, 0, err
	}
	for _, it := range items {
		total += it.entry.Size
	}
	return len(items), total, nil
}
