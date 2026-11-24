package adapter

import (
	"errors"
	"github.com/winezer0/codeindex/indexer"
	"os"
	"path/filepath"
	"testing"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// TestProjectPreparationStatistics detaches observed producer statistics and error paths.
func TestProjectPreparationStatistics(t *testing.T) {
	if got := projectPreparationDiagnostics(nil); got.Files != 0 || got.Languages != nil {
		t.Fatalf("nil result: %+v", got)
	}
	result := &indexer.IndexResult{FileCount: 7, NodeCount: 40, EdgeCount: 50, FailedFiles: []string{"broken.go"}, SkippedFiles: 2, QuarantinedFiles: 1}
	got := projectPreparationDiagnostics(result)
	if got.Files != 7 || got.Nodes != 40 || got.Edges != 50 || got.FailedFiles[0] != "broken.go" || got.SkippedFiles != 2 || got.QuarantinedFiles != 1 {
		t.Fatalf("observations: %+v", got)
	}
	result.FailedFiles[0] = "changed"
	if got.FailedFiles[0] != "broken.go" {
		t.Fatal("aliased mutable producer diagnostics")
	}
}

func TestGeneratorRequestPassesExclusionPatterns(t *testing.T) {
	patterns := []string{"node_modules/", "**/generated/**"}
	request := generatorRequest(graphapp.ProjectBuild{Root: t.TempDir(), ExcludePatterns: patterns, OverrideBuiltinExclusions: true})
	if len(request.IndexConfig.ExcludePatterns) != len(patterns) {
		t.Fatalf("index exclusion patterns = %v", request.IndexConfig.ExcludePatterns)
	}
	for index, pattern := range patterns {
		if request.IndexConfig.ExcludePatterns[index] != pattern {
			t.Fatalf("index exclusion patterns = %v", request.IndexConfig.ExcludePatterns)
		}
	}
	if !request.IndexConfig.OverrideBuiltinExclusions {
		t.Fatal("generator request dropped OverrideBuiltinExclusions")
	}
}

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
