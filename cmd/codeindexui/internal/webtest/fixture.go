// Package webtest provides isolated test setup shared by the command's packages.
package webtest

import (
	"os"
	"path/filepath"
	"testing"
)

// WriteMinimalWorkspaceIndex creates the existing two-file isolated lifecycle fixture.
func WriteMinimalWorkspaceIndex(t testing.TB, root string) {
	t.Helper()
	files := map[string]string{
		"main.go":      "package sample\nfunc Main() {}\n",
		"main_test.go": "package sample\nfunc TestMain() {}\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
