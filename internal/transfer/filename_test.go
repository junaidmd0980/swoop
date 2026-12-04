package transfer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "valid simple", input: "ok.txt", want: "ok.txt", wantErr: false},
		{name: "valid with spaces", input: "my report (final).pdf", want: "my report (final).pdf", wantErr: false},
		{name: "empty string", input: "", wantErr: true},
		{name: "single dot", input: ".", wantErr: true},
		{name: "double dot", input: "..", wantErr: true},
		{name: "directory traversal", input: "../../evil.sh", wantErr: true},
		{name: "windows backslash", input: `sub\evil.sh`, wantErr: true},
		{name: "windows reserved with ext", input: "CON.txt", wantErr: true},
		{name: "windows reserved lowercase", input: "nul", wantErr: true},
		{name: "control character", input: "bad\x00name.txt", wantErr: true},
		{name: "too long", input: strings.Repeat("a", 256), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SanitizeFilename(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SanitizeFilename(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("SanitizeFilename(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestUniquePath(t *testing.T) {
	dir := t.TempDir()

	// 1. No collision yet
	first := UniquePath(dir, "photo.jpg")
	wantFirst := filepath.Join(dir, "photo.jpg")
	if first != wantFirst {
		t.Fatalf("got %q, want %q", first, wantFirst)
	}

	// Create the first file to force a collision
	if err := os.WriteFile(first, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}

	// 2. First collision -> photo (1).jpg
	second := UniquePath(dir, "photo.jpg")
	wantSecond := filepath.Join(dir, "photo (1).jpg")
	if second != wantSecond {
		t.Fatalf("got %q, want %q", second, wantSecond)
	}

	// Create the second file to test incrementing to (2)
	if err := os.WriteFile(second, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}

	// 3. Second collision -> photo (2).jpg
	third := UniquePath(dir, "photo.jpg")
	wantThird := filepath.Join(dir, "photo (2).jpg")
	if third != wantThird {
		t.Fatalf("got %q, want %q", third, wantThird)
	}
}
