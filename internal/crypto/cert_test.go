package crypto

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGenerateEphemeralCert(t *testing.T) {
	cert, fp, err := GenerateEphemeralCert()
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(cert.Certificate) == 0 {
		t.Fatal("expected certificate DER bytes to be populated")
	}

	if cert.PrivateKey == nil {
		t.Fatal("expected private key to be populated")
	}

	if _, ok := cert.PrivateKey.(*ecdsa.PrivateKey); !ok {
		t.Fatalf("expected *ecdsa.PrivateKey, got %T", cert.PrivateKey)
	}

	if cert.Leaf == nil {
		t.Fatal("expected Leaf certificate to be populated")
	}

	// Parse the raw DER bytes to ensure the serialized certificate matches the template
	parsedCert, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatalf("failed to parse generated DER certificate: %v", err)
	}

	if parsedCert.Subject.CommonName != "ephemeral-peer" {
		t.Errorf("expected CommonName 'ephemeral-peer', got %q", parsedCert.Subject.CommonName)
	}

	now := time.Now()
	if now.Before(parsedCert.NotBefore) || now.After(parsedCert.NotAfter) {
		t.Errorf("certificate validity window invalid: NotBefore=%v, NotAfter=%v, Now=%v",
			parsedCert.NotBefore, parsedCert.NotAfter, now)
	}

	// Verify the returned fingerprint matches the raw DER bytes
	expectedFP := Fingerprint(cert.Certificate[0])
	if fp != expectedFP {
		t.Errorf("returned fingerprint %q does not match computed fingerprint %q", fp, expectedFP)
	}

	// Ensure two consecutive calls generate unique certificates and fingerprints
	_, fp2, err := GenerateEphemeralCert()
	if err != nil {
		t.Fatalf("second GenerateEphemeralCert failed: %v", err)
	}
	if fp == fp2 {
		t.Error("expected unique fingerprints for consecutive calls, got identical values")
	}
}

func TestFingerprint(t *testing.T) {
	input := []byte("test-certificate-der-data")
	sum := sha256.Sum256(input)
	expected := hex.EncodeToString(sum[:])

	actual := Fingerprint(input)
	if actual != expected {
		t.Errorf("expected fingerprint %q, got %q", expected, actual)
	}

	if len(actual) != 64 {
		t.Errorf("expected SHA-256 hex string length of 64, got %d", len(actual))
	}
}

func TestServerTLSConfig(t *testing.T) {
	cert, _, err := GenerateEphemeralCert()
	if err != nil {
		t.Fatalf("failed to generate cert: %v", err)
	}

	cfg := ServerTLSConfig(cert)
	if cfg == nil {
		t.Fatal("expected non-nil *tls.Config")
	}

	if cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("expected MinVersion TLS 1.3 (%d), got %d", tls.VersionTLS13, cfg.MinVersion)
	}

	if len(cfg.Certificates) != 1 {
		t.Fatalf("expected 1 certificate in config, got %d", len(cfg.Certificates))
	}
}

func TestNewPinnedHTTPClient(t *testing.T) {
	// Generate server certificate and start an unstarted httptest server
	serverCert, serverFP, err := GenerateEphemeralCert()
	if err != nil {
		t.Fatalf("failed to generate server cert: %v", err)
	}

	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pinned connection ok"))
	}))
	ts.TLS = ServerTLSConfig(serverCert)
	ts.StartTLS()
	defer ts.Close()

	t.Run("Success_MatchingFingerprint", func(t *testing.T) {
		client := NewPinnedHTTPClient(serverFP)
		resp, err := client.Get(ts.URL)
		if err != nil {
			t.Fatalf("expected request to succeed with matching fingerprint, got error: %v", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Errorf("expected status 200 OK, got %d", resp.StatusCode)
		}

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read response body: %v", err)
		}
		if string(body) != "pinned connection ok" {
			t.Errorf("expected body 'pinned connection ok', got %q", string(body))
		}
	})

	t.Run("Failure_MismatchedFingerprint", func(t *testing.T) {
		_, wrongFP, err := GenerateEphemeralCert()
		if err != nil {
			t.Fatalf("failed to generate wrong cert: %v", err)
		}

		client := NewPinnedHTTPClient(wrongFP)
		resp, err := client.Get(ts.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatal("expected request to fail due to fingerprint mismatch, but it succeeded")
		}

		if !strings.Contains(err.Error(), "certificate fingerprint mismatch") {
			t.Errorf("expected error to mention 'certificate fingerprint mismatch', got: %v", err)
		}
	})

	t.Run("Failure_EmptyExpectedFingerprint", func(t *testing.T) {
		client := NewPinnedHTTPClient("")
		resp, err := client.Get(ts.URL)
		if err == nil {
			resp.Body.Close()
			t.Fatal("expected request to fail with empty expected fingerprint, but it succeeded")
		}
	})

	t.Run("DirectVerifyPeerCertificate_NoCerts", func(t *testing.T) {
		client := NewPinnedHTTPClient(serverFP)
		transport, ok := client.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("expected *http.Transport, got %T", client.Transport)
		}

		err := transport.TLSClientConfig.VerifyPeerCertificate(nil, nil)
		if err == nil {
			t.Fatal("expected error when rawCerts is empty, got nil")
		}
		if !strings.Contains(err.Error(), "no peer certificate presented") {
			t.Errorf("expected 'no peer certificate presented' error, got: %v", err)
		}
	})
}
