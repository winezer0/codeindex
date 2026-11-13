package adapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// TestCopyIndexFailures covers cancelled copies and invalid filesystem endpoints.
func TestCopyIndexFailures(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.WriteFile(source, []byte("published facts"), 0600); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tc := range []struct {
		name, from, to string
		ctx            context.Context
	}{
		{"missing source", filepath.Join(root, "missing"), filepath.Join(root, "out"), t.Context()},
		{"bad destination", source, filepath.Join(root, "missing", "out"), t.Context()},
		{"cancelled", source, filepath.Join(root, "cancelled"), cancelled},
		{"directory source", root, filepath.Join(root, "directory"), t.Context()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := copyIndex(tc.ctx, tc.from, tc.to)
			if err == nil {
				t.Fatal("expected copy failure")
			}
			if tc.name == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
	if _, _, err := stagedPath(filepath.Join(root, "missing", "index.sqlite")); err == nil {
		t.Fatal("accepted missing staging directory")
	}
}

// TestUpdateRejectsMissingPublishedIndex prevents a failed copy from starting generation.
func TestUpdateRejectsMissingPublishedIndex(t *testing.T) {
	root := t.TempDir()
	_, err := updateProject(t.Context(), graphapp.ProjectBuild{Root: root, SourcePath: filepath.Join(root, "missing.sqlite"), OutputPath: filepath.Join(root, "staged.sqlite")})
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("update error=%v", err)
	}
}
