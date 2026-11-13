package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

// TestWorkbenchLoadNeverRepairsInvalidIndex exercises the actual production composition.
// This deterministic publication correctness gate stays enabled in short mode.
func TestWorkbenchLoadNeverRepairsInvalidIndex(t *testing.T) {
	active := t.TempDir()
	_, state, err := newWorkbench(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := state.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	webtest.WriteMinimalWorkspaceIndex(t, active)
	if err := state.OpenProject(t.Context(), workspace.OpenOptions{Root: active, Action: workspace.IndexActionRebuild}, nil); err != nil {
		t.Fatal(err)
	}
	if err := state.OpenProject(t.Context(), workspace.OpenOptions{Root: active, Action: workspace.IndexActionLoad}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"missing", "invalid"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\nfunc main(){}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			path := indexpath.Path(root, false)
			const invalid = "invalid published index"
			if name == "invalid" {
				if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := state.OpenProject(t.Context(), workspace.OpenOptions{Root: root, Action: workspace.IndexActionLoad}, nil); err == nil {
				t.Fatal("load accepted an unusable index")
			}
			if got := state.Metadata(); !got.Ready || got.Root != active {
				t.Fatalf("load failure lost active connection: %+v", got)
			}
			data, err := os.ReadFile(path)
			if name == "invalid" {
				if err != nil || string(data) != invalid {
					t.Fatalf("load changed published index: %q, %v", data, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("load generated index: %v", err)
			}
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if name == "invalid" {
				want = 2
			}
			if len(entries) != want {
				t.Fatalf("load created artifacts: %v", entries)
			}
		})
	}
}
