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
	require.Equal(t, "services/order", project.ID)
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
	require.Equal(t, ".", project.ID)
	require.Equal(t, ".", project.RelRoot)
}
func TestLookupRelPathFallsBackToRootProject(t *testing.T) {
	idx := New()
	require.NoError(t, idx.ScanRepo(t.TempDir()))
	project, ok := idx.LookupRelPath("main.go")
	require.True(t, ok)
	require.Equal(t, ".", project.ID)
}
func TestScanRepoRespectsGitignore(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexFile(t, root, ".gitignore", "ignored/\n")
	writeProjectIndexFile(t, root, "go.mod", "module root\n")
	writeProjectIndexFile(t, root, "ignored/go.mod", "module ignored\n")
	idx := New()
	require.NoError(t, idx.ScanRepo(root))
	projects := idx.Projects()
	require.Len(t, projects, 1)
	require.Equal(t, ".", projects[0].ID)
}
func TestScanRepoWithNilPolicyReturnsError(t *testing.T) {
	idx := New()
	require.ErrorContains(t, idx.ScanRepoWithPolicy(t.TempDir(), nil), "exclusion policy is nil")
}
func TestLookupRelPathDistinguishesSameNamedProjects(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexFile(t, root, "services/api/go.mod", "module services/api\n")
	writeProjectIndexFile(t, root, "tools/api/go.mod", "module tools/api\n")
	idx := New()
	require.NoError(t, idx.ScanRepo(root))
	services, ok := idx.LookupRelPath("services/api/main.go")
	require.True(t, ok)
	require.Equal(t, "services/api", services.ID)
	tools, ok := idx.LookupRelPath("tools/api/main.go")
	require.True(t, ok)
	require.Equal(t, "tools/api", tools.ID)
}

func TestLookupIDReturnsDiscoveredProjectRoot(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexFile(t, root, "services/api/api.csproj", `<Project />`)
	writeProjectIndexFile(t, root, "services/api/Program.cs", "class Program {}")
	idx := New()
	if err := idx.ScanRepo(root); err != nil {
		t.Fatal(err)
	}
	project, ok := idx.LookupID("services/api")
	if !ok || project.Root != filepath.Join(root, "services", "api") {
		t.Fatalf("project = %+v, found=%v", project, ok)
	}
}
func writeProjectIndexFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
