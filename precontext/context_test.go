package precontext

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanBuildsRepoScopedPrecontext(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/app\n\nrequire github.com/acme/lib v1.2.3\n")
	writeContextTestFile(t, root, "package.json", `{"dependencies":{"lodash":"^4.17.21"}}`)
	writeContextTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@/*":["src/*"]}}}`)
	writeContextTestFile(t, root, "src/app.ts", "export const x = 1\n")

	ctx := Scan(ScanInput{
		RootPath:    root,
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-a",
	})

	require.Empty(t, ctx.Errors)
	require.Equal(t, "repo-a", ctx.Repo.RepoPrefix)
	require.Equal(t, "ws-a", ctx.Repo.WorkspaceID)
	require.NotEmpty(t, ctx.Manifests)
	require.NotNil(t, ctx.PackageIndex)
	require.NotNil(t, ctx.ProjectIndex)
	require.NotNil(t, ctx.TSAliasCache)
	project, ok := ctx.ProjectIndex.LookupRelPath("src/app.ts")
	require.True(t, ok)
	require.Equal(t, filepath.Base(root), project.ID)
}

func writeContextTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
