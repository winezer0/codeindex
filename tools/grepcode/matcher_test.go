package grepcode

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchMatchesTextAndHonorsGlob(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("exec.Command(\"sh\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("exec.Command\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	searcher, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	result, err := searcher.Search(context.Background(), Request{Pattern: `exec\.Command`, Glob: "*.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].FilePath != "main.go" || result.Matches[0].Line != 1 {
		t.Fatalf("matches = %+v", result.Matches)
	}
}
func TestSearchRejectsTraversalAndBoundsResults(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(strings.Repeat("hit\n", 4)), 0o600); err != nil {
		t.Fatal(err)
	}
	searcher, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := searcher.Search(context.Background(), Request{Pattern: "hit", Path: ".."}); err == nil {
		t.Fatal("traversal error = nil")
	}
	result, err := searcher.Search(context.Background(), Request{Pattern: "hit", MaxResults: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 2 || !result.Truncated {
		t.Fatalf("bounded result = %+v", result)
	}
}

func TestSearchPreservesPathGlobAndAllowedFileSemantics(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(source, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"main.go": "hit\n", "nested/other.go": "hit\n"} {
		if err := os.WriteFile(filepath.Join(source, filepath.FromSlash(name)), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	searcher, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	result, err := searcher.Search(context.Background(), Request{
		Pattern: "hit", Path: "src", Glob: "nested/*.go", AllowedPaths: []string{"nested/other.go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 1 || result.Matches[0].FilePath != "nested/other.go" {
		t.Fatalf("matches = %+v", result.Matches)
	}
	result, err = searcher.Search(context.Background(), Request{
		Pattern: "hit", Path: "src", AllowedPaths: []string{"nested"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Matches) != 0 {
		t.Fatalf("directory unexpectedly treated as an allowed file: %+v", result.Matches)
	}
}
