package transfer

import (
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/junaidmd0980/swoop/internal/protocol"
)

const (
	maxFiles   = 20000
	maxPathLen = 1024
	maxDepth   = 32
)

func validateRelPath(p string) error {
	if p == "" || len(p) > maxPathLen || strings.HasPrefix(p, "/") || strings.ContainsRune(p, '\\') {
		return errors.New("invalid path")
	}
	parts := strings.Split(p, "/")
	if len(parts) > maxDepth {
		return errors.New("path too deep")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, ':') {
			return errors.New("invalid path component")
		}
		clean, err := SanitizeFilename(part)
		if err != nil || clean != part {
			return errors.New("unsafe name")
		}
	}
	return nil
}

func ValidateOffer(o protocol.TransferOffer) (int64, error) {
	if o.Version != 2 {
		return 0, errors.New("incompatible Swoop version, please update both sides")
	}
	if len(o.Files) == 0 {
		return 0, errors.New("no files offered")
	}
	if len(o.Files) > maxFiles {
		return 0, errors.New("too many files")
	}

	var total int64
	seen := map[string]bool{}
	for _, f := range o.Files {
		if err := validateRelPath(f.Path); err != nil {
			return 0, fmt.Errorf("%q: %w", f.Path, err)
		}
		key := strings.ToLower(f.Path)
		if seen[key] {
			return 0, fmt.Errorf("duplicate path %q", f.Path)
		}
		seen[key] = true

		if f.Size < 0 || len(f.SHA256) != 64 {
			return 0, fmt.Errorf("%q: bad size or hash", f.Path)
		}
		if _, err := hex.DecodeString(f.SHA256); err != nil {
			return 0, fmt.Errorf("%q: bad hash", f.Path)
		}
		if total > math.MaxInt64-f.Size {
			return 0, errors.New("total size overflow")
		}
		total += f.Size
	}
	return total, nil
}

func cleanSender(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}
