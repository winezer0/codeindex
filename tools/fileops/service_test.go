package fileops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contract "github.com/winezer0/codeindex/tools/toolscontract"
)

// TestReadSourcePreservesBoundaries keeps parser input byte-exact and enforces the existing read policy.
func TestReadSourcePreservesBoundaries(t *testing.T) {
	root := t.TempDir()
	const source = "package p\r\nfunc f() {}\r\n"
	if err := os.WriteFile(filepath.Join(root, "source.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, file string
		allowed    []string
		maxBytes   int64
		cancelled  bool
		wantError  bool
	}{
		{"raw CRLF", "source.go", []string{"source.go"}, 0, false, false},
		{"inventory", "source.go", []string{"other.go"}, 0, false, true},
		{"escape", "../source.go", nil, 0, false, true},
		{"size ceiling", "source.go", nil, 1, false, true},
		{"cancelled", "source.go", nil, 0, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, err := New(Config{RepoRoot: root, MaxFileBytes: test.maxBytes})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if test.cancelled {
				cancel()
			}
			got, err := service.ReadSource(ctx, test.file, test.allowed)
			if (err != nil) != test.wantError || !test.wantError && string(got) != source || test.wantError && got != nil {
				t.Fatalf("source=%q error=%v", got, err)
			}
			if test.cancelled && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancellation error=%v", err)
			}
		})
	}
}

// TestSourceByteReadErrors covers stat and directory-read failures at the shared byte boundary.
func TestSourceByteReadErrors(t *testing.T) {
	root := t.TempDir()
	service, err := New(Config{RepoRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "missing.go"), root} {
		if data, err := service.readSourceBytes(path); err == nil || data != nil {
			t.Fatalf("path=%s data=%q error=%v", path, data, err)
		}
	}
}

func TestServiceReadRange(t *testing.T) {
	root := testRoot(t)
	service, err := New(Config{RepoRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	read, err := service.ReadFile(context.Background(), contract.ReadFileRequest{FilePath: "main.go", StartLine: 2, EndLine: 2})
	if err != nil || read.Content != "func main() {}" || read.StartLine != 2 {
		t.Fatalf("read = %#v, error = %v", read, err)
	}
	rangeRead, err := service.ReadFile(context.Background(), contract.ReadFileRequest{FilePath: "main.go", StartLine: 2, EndLine: 2, Context: 1})
	if err != nil || !strings.Contains(rangeRead.Content, "package main") || !strings.Contains(rangeRead.Content, "func main") {
		t.Fatalf("range read = %#v, error = %v", rangeRead, err)
	}
}

func TestServiceRendersLineNumbersOnlyWhenRequested(t *testing.T) {
	service, err := New(Config{RepoRoot: testRoot(t)})
	if err != nil {
		t.Fatal(err)
	}
	include := true
	read, err := service.ReadFile(context.Background(), contract.ReadFileRequest{
		FilePath: "main.go", IncludeLineNumbers: &include,
	})
	if err != nil || read.Content != "1 | package main\n2 | func main() {}\n3 | " {
		t.Fatalf("numbered read = %#v, error = %v", read, err)
	}
	snippet, err := service.ReadFile(context.Background(), contract.ReadFileRequest{
		FilePath: "main.go", StartLine: 2, EndLine: 2, Context: 1, IncludeLineNumbers: &include,
	})
	if err != nil || !strings.Contains(snippet.Content, "1 | package main") || !strings.Contains(snippet.Content, "2 | func main() {}") {
		t.Fatalf("numbered snippet = %#v, error = %v", snippet, err)
	}
}
func TestServiceRejectsPathAndInventoryEscapes(t *testing.T) {
	root := testRoot(t)
	service, err := New(Config{RepoRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReadFile(context.Background(), contract.ReadFileRequest{FilePath: "../outside.go"}); !strings.Contains(err.Error(), "outside repository root") {
		t.Fatalf("path error = %v", err)
	}
	if _, err := service.ReadFile(context.Background(), contract.ReadFileRequest{FilePath: "main.go", AllowedPaths: []string{"other.go"}}); !strings.Contains(err.Error(), "allowed inventory") {
		t.Fatalf("inventory error = %v", err)
	}
}
func TestServiceListsBoundedFiles(t *testing.T) {
	root := testRoot(t)
	service, err := New(Config{RepoRoot: root, MaxListLimit: 1})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.GlobFiles(context.Background(), contract.GlobFilesRequest{Pattern: "*.go"})
	if err != nil || len(result.Files) != 1 || !result.Truncated {
		t.Fatalf("glob = %#v, error = %v", result, err)
	}
}
func testRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other.txt"), []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "util.go"), []byte("package util\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}
