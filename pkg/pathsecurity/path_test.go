package pathsecurity

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWithinAcceptsSlashSeparatedPaths(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	inside := filepath.Join(root, "pkg", "file.go")
	if !IsWithin(filepath.ToSlash(root), filepath.ToSlash(inside)) {
		t.Fatal("slash-separated descendant should remain within root")
	}
	if IsWithin(root, filepath.Join(root, "..", "outside")) {
		t.Fatal("parent traversal must escape root")
	}
}

func TestResolveWithinRejectsEscapingSymlink(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, _, err := ResolveWithin(root, filepath.Join("link", "secret.txt"))
	if err == nil {
		t.Fatal("escaping symlink should be rejected")
	}
}
