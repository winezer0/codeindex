package adapter

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestPublishMissingNeverReplacesExistingIndex covers success, concurrent publication, and filesystem failure.
func TestPublishMissingNeverReplacesExistingIndex(t *testing.T) {
	root := t.TempDir()
	staged, path := filepath.Join(root, "staged.sqlite"), filepath.Join(root, "codeindex.sqlite")
	if err := os.WriteFile(staged, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishMissing(staged, path); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(staged); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := publishMissing(staged, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("concurrent publication error=%v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first" {
		t.Fatalf("published facts overwritten: %q %v", data, err)
	}
	// A failed workbench replacement must restore the index first created by audit admission.
	if err := replaceAtomically(filepath.Join(root, "missing"), path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("replacement failure=%v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil || string(data) != "first" {
		t.Fatalf("audit-created index lost during rollback: %q %v", data, err)
	}
	if err := publishMissing(filepath.Join(root, "missing"), filepath.Join(root, "other.sqlite")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing staging error=%v", err)
	}
}

// TestMissingIndexStagingFailureDoesNotCreateDirectories verifies failure before generation has no side effects.
func TestMissingIndexStagingFailureDoesNotCreateDirectories(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	path, cleanup, err := stagedPath(filepath.Join(root, "codeindex.sqlite"))
	if !errors.Is(err, os.ErrNotExist) || path != "" {
		t.Fatalf("staging path=%q error=%v", path, err)
	}
	cleanup()
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("failed staging created a directory: %v", err)
	}
}
