package main

import (
	"os"
	"testing"

	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

// prepareE2eGoFixture builds a current-contract index without modifying the shared source fixture.
func prepareE2eGoFixture(t *testing.T, source string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}
	path := indexpath.Path(root, false)
	for _, copied := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(copied); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if _, err := indexprep.Generate(t.Context(), indexprep.DefaultRequest(root)); err != nil {
		t.Fatal(err)
	}
	return root
}
