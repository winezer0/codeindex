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

func TestScanLayoutDiscoversWorkspaceRepos(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "package.json", `{"workspaces":["packages/*"]}`)
	writeContextTestFile(t, root, "packages/api/package.json", `{"name":"api"}`)
	writeContextTestFile(t, root, "packages/web/package.json", `{"name":"web"}`)

	layout := ScanLayout(ScanInput{
		RootPath:    root,
		WorkspaceID: "custom-ws",
	})

	require.Empty(t, layout.Errors)
	require.True(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 2)
	require.Equal(t, "custom-ws", layout.WorkspaceID)

	prefixes := map[string]bool{}
	for _, repoCtx := range layout.Repos {
		prefixes[repoCtx.Repo.RepoPrefix] = true
		require.Equal(t, "custom-ws", repoCtx.Repo.WorkspaceID)
		require.NotNil(t, repoCtx.ProjectIndex)
	}
	require.True(t, prefixes["api"])
	require.True(t, prefixes["web"])
}

func TestScanLayoutDiscoversNestedGitRepo(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/parent\n")
	writeContextTestFile(t, root, "service/.git/HEAD", "ref: refs/heads/main\n")
	writeContextTestFile(t, root, "service/go.mod", "module example.com/service\n")

	layout := ScanLayout(ScanInput{RootPath: root})

	require.Empty(t, layout.Errors)
	require.True(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 2)

	byPrefix := map[string]*Context{}
	for _, repoCtx := range layout.Repos {
		byPrefix[repoCtx.Repo.RepoPrefix] = repoCtx
	}
	require.NotNil(t, byPrefix["example.com/parent"])
	require.NotNil(t, byPrefix["example.com/service"])
	require.Equal(t, []string{"service"}, byPrefix["example.com/parent"].ExcludedRelRoots)
	require.Empty(t, byPrefix["example.com/service"].ExcludedRelRoots)
}

func writeContextTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
