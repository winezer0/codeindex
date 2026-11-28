package testdata_indexer_test

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRealProjectIsolationPreservesSnapshot verifies provider output cannot modify the pinned input.
func TestRealProjectIsolationPreservesSnapshot(t *testing.T) {
	source := otherFixturePath("lexical-real-projects", "dapper")
	files, sources, digest := realProjectSnapshotDigest(t, source)
	for range 2 {
		root := isolatedRealProject(t, "dapper", "Dapper")
		output := filepath.Join(root, "obj", "test-provider-output.cs")
		if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(output, []byte("// Generated provider output.\n"), 0644); err != nil {
			t.Fatal(err)
		}
		gotFiles, gotSources, gotDigest := realProjectSnapshotDigest(t, source)
		if files != gotFiles || sources != gotSources || digest != gotDigest {
			t.Fatalf("upstream fixture changed: files %d/%d, sources %d/%d, hash %s/%s", files, gotFiles, sources, gotSources, digest, gotDigest)
		}
	}
}
