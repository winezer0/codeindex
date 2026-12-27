package testdata_indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/internal/testfixture"
)

var vulnDemoRoot = func() string {
	root, err := testfixture.Path("")
	if err != nil {
		panic(err)
	}
	return filepath.Clean(root)
}()

// isolatedRealProject copies a complete upstream checkout before any provider can write build artifacts.
func isolatedRealProject(t *testing.T, names ...string) string {
	t.Helper()
	parts := strings.Split(filepath.ToSlash(filepath.Join(names...)), "/")
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(otherFixturePath("lexical-real-projects", parts[0]))); err != nil {
		t.Fatalf("copy real project fixture: %v", err)
	}
	return filepath.Join(root, filepath.Join(parts[1:]...))
}

func easyFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "easy"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}
func otherFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "others"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}

// simpleFixturePath returns a path under the shared simple fixture tree.
func simpleFixturePath(names ...string) string {
	parts := append([]string{vulnDemoRoot, "simple"}, names...)
	for i := 2; i < len(parts); i++ {
		parts[i] = filepath.FromSlash(parts[i])
	}
	return filepath.Join(parts...)
}
func fixturePath(name string) string {
	switch strings.ToLower(name) {
	case "c", "cpp", "cs", "dart", "go", "groovy", "java", "js", "kotlin", "php", "python", "ruby", "rust", "scala", "ts":
		return easyFixturePath(name)
	default:
		return otherFixturePath(name)
	}
}
