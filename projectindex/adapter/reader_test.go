package adapter

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestReaderDoesNotBuildMissingIndex proves consumer admission cannot create persisted facts.
func TestReaderDoesNotBuildMissingIndex(t *testing.T) {
	root := t.TempDir()
	reader, err := NewLocalReader()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reader.Prepare(t.Context(), root, false); err == nil {
		t.Fatal("missing index was accepted")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("consumer created files: %v %v", entries, err)
	}
}

// TestReaderSnapshotSurvivesPublication verifies Windows file replacement and frozen audit facts.
func TestReaderSnapshotSurvivesPublication(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main() {}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	request := indexprep.DefaultRequest(root)
	request.IndexConfig.EnableGoAnalysis = false
	request.IndexConfig.EnableLSP = false
	request.IndexConfig.EnableSCIP = false
	request.IndexConfig.EnableTSTypes = false
	if _, err := indexprep.Generate(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	reader, err := NewLocalReader()
	if err != nil {
		t.Fatal(err)
	}
	index, err := reader.Prepare(t.Context(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := index.Close(nil); err != nil {
			t.Error(err)
		}
	})
	// A private snapshot must not hold the published path open.
	published := filepath.Join(root, "codeindex.sqlite")
	if err := os.Rename(published, published+".previous"); err != nil {
		t.Fatalf("consumer pinned published database: %v", err)
	}
	if err := index.Queries.WithService(context.Background(), func(service *queryserv.Service) error {
		result, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Text: "main"})
		if err != nil {
			return err
		}
		found := false
		for _, node := range result.Nodes {
			if node.Name == "main" {
				found = true
			}
		}
		if !found {
			t.Fatalf("frozen audit facts missing: %+v", result.Nodes)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := index.Close(nil); err != nil {
		t.Fatal(err)
	}
}

// TestSnapshotFailureCleansTemporaryResources rejects missing and invalid source databases.
func TestSnapshotFailureCleansTemporaryResources(t *testing.T) {
	for _, name := range []string{"missing.sqlite", "invalid.sqlite"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("TMP", root)
			path := filepath.Join(root, name)
			if name == "invalid.sqlite" {
				if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := openSnapshot(t.Context(), path); err == nil {
				t.Fatal("invalid snapshot accepted")
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if entry.IsDir() {
					t.Fatalf("snapshot leaked: %s", entry.Name())
				}
			}
		})
	}
}

// TestSnapshotUnavailableTemporaryDirectory preserves the source when snapshot staging cannot start.
func TestSnapshotUnavailableTemporaryDirectory(t *testing.T) {
	source := filepath.Join(t.TempDir(), "published.sqlite")
	const original = "published facts"
	if err := os.WriteFile(source, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMP", missing)
	t.Setenv("TEMP", missing)
	t.Setenv("TMPDIR", missing)
	backend, err := openSnapshot(t.Context(), source)
	if backend != nil || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot=%v error=%v", backend, err)
	}
	data, err := os.ReadFile(source)
	if err != nil || string(data) != original {
		t.Fatalf("snapshot failure changed source: %q, %v", data, err)
	}
}

// snapshotCancelContext cancels the real context once copying has written a chunk.
type snapshotCancelContext struct {
	context.Context
	cancel    context.CancelFunc
	directory string
	copied    bool
}

// Err observes copy progress to deterministically cancel an in-flight filesystem copy.
func (ctx *snapshotCancelContext) Err() error {
	paths, err := filepath.Glob(filepath.Join(ctx.directory, "codeindex-reader-*", "codeindex.sqlite"))
	if err != nil {
		panic(err)
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err == nil && info.Size() > 0 {
			ctx.copied = true
			ctx.cancel()
		}
	}
	return ctx.Context.Err()
}

// TestSnapshotCancellationCleansPartialCopy exercises cancellation before and during copying.
func TestSnapshotCancellationCleansPartialCopy(t *testing.T) {
	for _, phase := range []string{"before", "during"} {
		t.Run(phase, func(t *testing.T) {
			source := filepath.Join(t.TempDir(), "published.sqlite")
			payload := bytes.Repeat([]byte("published facts"), 32768)
			if err := os.WriteFile(source, payload, 0600); err != nil {
				t.Fatal(err)
			}
			temporary := t.TempDir()
			t.Setenv("TMP", temporary)
			t.Setenv("TEMP", temporary)
			t.Setenv("TMPDIR", temporary)
			base, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx := &snapshotCancelContext{Context: base, cancel: cancel, directory: temporary}
			if phase == "before" {
				cancel()
			}
			backend, err := openSnapshot(ctx, source)
			if backend != nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("snapshot=%v error=%v", backend, err)
			}
			if phase == "during" && !ctx.copied {
				t.Fatal("test never cancelled an active copy")
			}
			entries, err := os.ReadDir(temporary)
			if err != nil || len(entries) != 0 {
				t.Fatalf("cancelled snapshot leaked artifacts: %v, %v", entries, err)
			}
			actual, err := os.ReadFile(source)
			if err != nil || !bytes.Equal(actual, payload) {
				t.Fatalf("cancelled copy changed published facts: %v", err)
			}
		})
	}
}
