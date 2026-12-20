package adapter

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	graphapp "github.com/winezer0/codeindex/projectindex"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
	"github.com/winezer0/codeindex/projectindex/indexpath"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestAuditPreparerCreatesOnlyMissingIndexes is a required real publication and admission gate.
func TestAuditPreparerCreatesOnlyMissingIndexes(t *testing.T) {
	for _, tests := range []bool{false, true} {
		t.Run(map[bool]string{false: "production", true: "include tests"}[tests], func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, "app.py")
			if err := os.WriteFile(file, []byte("def original():\n    return 1\n"), 0600); err != nil {
				t.Fatal(err)
			}
			preparer, err := NewLocalAuditPreparer()
			if err != nil {
				t.Fatal(err)
			}
			index, err := preparer.Prepare(t.Context(), root, tests)
			if err != nil {
				t.Fatal(err)
			}
			if index.Action != graphdomain.ActionGenerated || index.Path != indexpath.Path(root, tests) {
				t.Fatalf("unexpected creation: action=%s path=%s", index.Action, index.Path)
			}
			if err := index.Close(nil); err != nil {
				t.Fatal(err)
			}
			loader, err := NewLocalLoader()
			if err != nil {
				t.Fatal(err)
			}
			loaded, err := loader.Load(t.Context(), root, tests)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Action != graphdomain.ActionReused {
				t.Fatalf("strict loader changed action: %s", loaded.Action)
			}
			if err := loaded.Close(nil); err != nil {
				t.Fatal(err)
			}
			legacy, err := NewLocalPreparer()
			if err != nil {
				t.Fatal(err)
			}
			ensured, err := legacy.Prepare(t.Context(), root, tests)
			if err != nil {
				t.Fatal(err)
			}
			if ensured.Action != graphdomain.ActionReused {
				t.Fatalf("ensure did not reuse generated facts: %s", ensured.Action)
			}
			if err := ensured.Close(nil); err != nil {
				t.Fatal(err)
			}
			path := indexpath.Path(root, tests)
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("def changed():\n    return 2\n"), 0600); err != nil {
				t.Fatal(err)
			}
			reused, err := preparer.Prepare(t.Context(), root, tests)
			if err != nil {
				t.Fatal(err)
			}
			if reused.Action != graphdomain.ActionReused {
				t.Fatalf("existing index was mutated: %s", reused.Action)
			}
			err = reused.Queries.WithService(t.Context(), func(service *queryserv.Service) error {
				page, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Text: "changed"})
				if len(page.Nodes) != 0 {
					t.Error("existing index was silently updated")
				}
				return err
			})
			if err := reused.Close(err); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("existing index bytes changed: %v", err)
			}
		})
	}
}

func TestAuditPreparerUsesExistingPublishedDataflowCapability(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc source() string { return \"value\" }\nfunc main() { _ = source() }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	preparer, err := NewLocalAuditPreparer()
	if err != nil {
		t.Fatal(err)
	}
	built, err := preparer.(graphapp.PolicyPreparer).PrepareWithOptions(t.Context(), root, graphapp.PrepareOptions{DataflowMode: graphapp.DataflowModeBasic})
	if err != nil {
		t.Fatal(err)
	}
	if !built.BaseValueFlowEnabled || built.DataflowMode != graphapp.DataflowModeBasic {
		t.Fatalf("basic index did not publish its capability: %+v", built)
	}
	if err := built.Close(nil); err != nil {
		t.Fatal(err)
	}

	requestedOff, err := preparer.(graphapp.PolicyPreparer).PrepareWithOptions(t.Context(), root, graphapp.PrepareOptions{DataflowMode: graphapp.DataflowModeOff})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := requestedOff.Close(nil); err != nil {
			t.Error(err)
		}
	}()
	if requestedOff.Action != graphdomain.ActionReused || !requestedOff.BaseValueFlowEnabled || requestedOff.DataflowMode != graphapp.DataflowModeBasic {
		t.Fatalf("audit preparation did not follow the existing published capability: %+v", requestedOff)
	}
}

// TestAuditPreparerPreservesInvalidIndexes rejects invalid databases without implicit repair.
func TestAuditPreparerPreservesInvalidIndexes(t *testing.T) {
	root := t.TempDir()
	path := indexpath.Path(root, false)
	const invalid = "invalid published database"
	if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	preparer, err := NewLocalAuditPreparer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preparer.Prepare(t.Context(), root, false); err == nil {
		t.Fatal("invalid index accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != invalid {
		t.Fatalf("invalid index was repaired: %q %v", after, err)
	}
}

// TestAuditPreparerCancellationDoesNotPublish verifies admission cancellation preserves a missing index.
func TestAuditPreparerCancellationDoesNotPublish(t *testing.T) {
	root := t.TempDir()
	preparer, err := NewLocalAuditPreparer()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := preparer.Prepare(ctx, root, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled admission error=%v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cancelled admission left files: %v %v", entries, err)
	}
}

// TestAuditPreparerRejectsMissingRoot ensures a mistyped code path does not create a directory or database.
func TestAuditPreparerRejectsMissingRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	preparer, err := NewLocalAuditPreparer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preparer.Prepare(t.Context(), root, false); err == nil {
		t.Fatal("missing source directory accepted")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("missing source directory was created: %v", err)
	}
}

// TestCancelledNativeQueryOpenPreservesIndex checks cancellation at the shared native adapter boundary.
func TestCancelledNativeQueryOpenPreservesIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "codeindex.sqlite")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	backend, err := localDependencies().Open(ctx, path)
	if backend != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled open backend=%v error=%v", backend, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cancelled open touched missing database: %v", err)
	}
}
