package transfer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true,
	"COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true,
	"LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func SanitizeFilename(name string) (string, error) {
	if name == "" || name == "." || name == ".." {
		return "", errors.New("filename cannot be empty or relative directory")
	}

	if len(name) > 255 {
		return "", errors.New("filename exceeds 255 bytes")
	}

	if strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return "", errors.New("filename cannot contain path separators")
	}

	for _, r := range name {
		if unicode.IsControl(r) {
			return "", errors.New("filename cannot contain control characters")
		}
	}

	base := strings.TrimSuffix(name, filepath.Ext(name))
	if windowsReservedNames[strings.ToUpper(base)] {
		return "", fmt.Errorf("filename uses reserved windows device name: %s", base)
	}

	return name, nil
}

func UniquePath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}

	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)

	for i := 1; ; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", base, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}
