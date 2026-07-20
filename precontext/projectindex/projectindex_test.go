package projectindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLookupRelPathUsesLongestProjectRoot(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexFile(t, root, "go.mod", "module root\n")
	writeProjectIndexFile(t, root, "services/order/go.mod", "module order\n")
	writeProjectIndexFile(t, root, "services/order/main.go", "package order\n")

	idx := New()
	require.NoError(t, idx.ScanRepo(root))

	project, ok := idx.LookupRelPath("services/order/main.go")
	require.True(t, ok)
	require.Equal(t, "order", project.ID)
	require.Equal(t, filepath.Join(root, "services", "order"), project.Root)
	require.Equal(t, "services/order", project.RelRoot)
}

func TestLookupRelPathMatchesRootProject(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexFile(t, root, "package.json", `{"name":"app"}`)
	writeProjectIndexFile(t, root, "src/app.ts", "export const x = 1\n")

	idx := New()
	require.NoError(t, idx.ScanRepo(root))

	project, ok := idx.LookupRelPath("src/app.ts")
	require.True(t, ok)
	require.Equal(t, filepath.Base(root), project.ID)
	require.Equal(t, ".", project.RelRoot)
}

func TestLookupRelPathNoProject(t *testing.T) {
	idx := New()
	require.NoError(t, idx.ScanRepo(t.TempDir()))

	_, ok := idx.LookupRelPath("main.go")
	require.False(t, ok)
}

func writeProjectIndexFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
