package crypto

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestHashFile(t *testing.T) {
	t.Run("ValidFileWithContent", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "sample.txt")
		content := []byte("hello ephemeral peer-to-peer world")

		if err := os.WriteFile(filePath, content, 0600); err != nil {
			t.Fatalf("failed to write temp file: %v", err)
		}

		sum := sha256.Sum256(content)
		expectedDigest := hex.EncodeToString(sum[:])
		expectedSize := int64(len(content))

		digest, size, err := HashFile(filePath)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if digest != expectedDigest {
			t.Errorf("expected digest %q, got %q", expectedDigest, digest)
		}
		if size != expectedSize {
			t.Errorf("expected size %d, got %d", expectedSize, size)
		}
	})

	t.Run("EmptyFile", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "empty.txt")

		if err := os.WriteFile(filePath, []byte{}, 0600); err != nil {
			t.Fatalf("failed to write empty temp file: %v", err)
		}

		// SHA-256 of empty input
		emptySum := sha256.Sum256(nil)
		expectedDigest := hex.EncodeToString(emptySum[:])

		digest, size, err := HashFile(filePath)
		if err != nil {
			t.Fatalf("expected no error for empty file, got %v", err)
		}

		if digest != expectedDigest {
			t.Errorf("expected digest %q, got %q", expectedDigest, digest)
		}
		if size != 0 {
			t.Errorf("expected size 0, got %d", size)
		}
	})

	t.Run("LargeFileMultiBufferCopy", func(t *testing.T) {
		tmpDir := t.TempDir()
		filePath := filepath.Join(tmpDir, "large.bin")

		// 1 MB payload to ensure io.Copy streams across multiple internal buffers
		content := bytes.Repeat([]byte("A"), 1024*1024)
		if err := os.WriteFile(filePath, content, 0600); err != nil {
			t.Fatalf("failed to write large temp file: %v", err)
		}

		sum := sha256.Sum256(content)
		expectedDigest := hex.EncodeToString(sum[:])
		expectedSize := int64(len(content))

		digest, size, err := HashFile(filePath)
		if err != nil {
			t.Fatalf("expected no error for large file, got %v", err)
		}

		if digest != expectedDigest {
			t.Errorf("expected digest %q, got %q", expectedDigest, digest)
		}
		if size != expectedSize {
			t.Errorf("expected size %d, got %d", expectedSize, size)
		}
	})

	t.Run("NonExistentFile", func(t *testing.T) {
		tmpDir := t.TempDir()
		missingPath := filepath.Join(tmpDir, "does-not-exist.txt")

		digest, size, err := HashFile(missingPath)
		if err == nil {
			t.Fatal("expected error for non-existent file, got nil")
		}
		if !os.IsNotExist(err) {
			t.Errorf("expected os.IsNotExist error, got %v", err)
		}
		if digest != "" {
			t.Errorf("expected empty digest on error, got %q", digest)
		}
		if size != 0 {
			t.Errorf("expected size 0 on error, got %d", size)
		}
	})

	t.Run("DirectoryPathFailsOnCopy", func(t *testing.T) {
		tmpDir := t.TempDir()

		// Opening a directory succeeds on Unix-like OSes, triggering the io.Copy error branch
		digest, size, err := HashFile(tmpDir)
		if err == nil {
			t.Fatal("expected error when hashing a directory, got nil")
		}
		if digest != "" {
			t.Errorf("expected empty digest on error, got %q", digest)
		}
		if size != 0 {
			t.Errorf("expected size 0 on error, got %d", size)
		}
	})
}
