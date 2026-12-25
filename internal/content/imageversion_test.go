package content

import (
	"os"
	"path/filepath"
	"testing"
)

// A replaced image gets a new version; a missing one has none.
func TestImageVersion(t *testing.T) {
	file := filepath.Join(t.TempDir(), "banner.png")
	if v := ImageVersion(file); v != "" {
		t.Errorf("a missing file: %q", v)
	}
	write := func(s string) string {
		if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		return ImageVersion(file)
	}
	first := write("one")
	if first == "" || ImageVersion(file) != first {
		t.Errorf("an unchanged file keeps its version: %q", first)
	}
	if second := write("another"); second == "" || second == first {
		t.Errorf("a replaced file gets a new version: %q", second)
	}
}
