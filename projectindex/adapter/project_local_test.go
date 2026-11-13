package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestReplaceAtomically verifies publication removes stale sidecars and backup files.
func TestReplaceAtomically(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "codeindex.sqlite")
	staged := filepath.Join(dir, "staged.sqlite")
	for path, content := range map[string]string{target: "old", target + "-wal": "wal", staged: "new"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := replaceAtomically(staged, target); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(target)
	if err != nil || string(content) != "new" {
		t.Fatalf("target = %q, %v", content, err)
	}
	for _, path := range []string{staged, target + "-wal", target + ".previous"} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("artifact %q remains: %v", path, err)
		}
	}
}
