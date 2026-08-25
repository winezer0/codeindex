package precontext

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/excludes"
)

func TestScanLayoutContextStopsBeforePhase0WhenCancelled(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/cancelled\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	layout := ScanLayoutContext(ctx, ScanInput{RootPath: root})

	require.ErrorIs(t, errors.Join(layout.Errors...), context.Canceled)
	require.Empty(t, layout.Repos)
}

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
	require.Equal(t, "repo-a|.", ctx.Repo.RepoPrefix)
	require.Equal(t, "ws-a", ctx.Repo.WorkspaceID)
	require.NotEmpty(t, ctx.Manifests)
	require.NotNil(t, ctx.PackageIndex)
	require.NotNil(t, ctx.ProjectIndex)
	require.NotNil(t, ctx.ModuleIndex)
	require.NotNil(t, ctx.TSAliasCache)
	project, ok := ctx.ProjectIndex.LookupRelPath("src/app.ts")
	require.True(t, ok)
	require.Equal(t, ".", project.ID)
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
	require.True(t, prefixes["api|packages/api"])
	require.True(t, prefixes["web|packages/web"])
}

func TestScanLayoutQualifiesDuplicateRepoNamesByRealpath(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "package.json", `{"workspaces":["packages/*"]}`)
	writeContextTestFile(t, root, "packages/first/package.json", `{"name":"api"}`)
	writeContextTestFile(t, root, "packages/second/package.json", `{"name":"api"}`)

	layout := ScanLayout(ScanInput{RootPath: root, WorkspaceID: "workspace"})

	require.Empty(t, layout.Errors)
	require.Len(t, layout.Repos, 2)
	prefixes := map[string]bool{}
	for _, repoCtx := range layout.Repos {
		prefixes[repoCtx.Repo.RepoPrefix] = true
	}
	require.True(t, prefixes["api|packages/first"])
	require.True(t, prefixes["api|packages/second"])
}

func TestScanLayoutDiscoversNestedGitRepo(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/parent\n")
	writeContextTestFile(t, root, "service/.git/HEAD", "ref: refs/heads/main\n")
	writeContextTestFile(t, root, "service/go.mod", "module example.com/service\n")
	writeContextTestFile(t, root, "service/nested.go", "package nested\n")

	layout := ScanLayout(ScanInput{RootPath: root})

	require.Empty(t, layout.Errors)
	require.True(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 2)

	byPrefix := map[string]*Context{}
	for _, repoCtx := range layout.Repos {
		byPrefix[repoCtx.Repo.RepoPrefix] = repoCtx
	}
	require.NotNil(t, byPrefix["example.com/parent|."])
	require.NotNil(t, byPrefix["example.com/service|service"])
	parentPolicy := byPrefix["example.com/parent|."].ExclusionPolicy
	childPolicy := byPrefix["example.com/service|service"].ExclusionPolicy
	require.NotNil(t, parentPolicy)
	require.NotNil(t, childPolicy)
	parentMatch, err := parentPolicy.Match(filepath.Join(root, "service"), true)
	require.NoError(t, err)
	require.True(t, parentMatch)
	childMatch, err := childPolicy.Match(filepath.Join(root, "service", "nested.go"), false)
	require.NoError(t, err)
	require.False(t, childMatch)
	require.Empty(t, byPrefix["example.com/parent|."].PackageIndex.PackageToDirs("nested"))
	require.Contains(t, byPrefix["example.com/service|service"].PackageIndex.PackageToDirs("nested"), ".")
}

func TestScanUsesUnifiedExclusionPolicy(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/app\n")
	writeContextTestFile(t, root, "generated/output.go", "package generated\n")
	writeContextTestFile(t, root, "generated/go.mod", "module generated\n")

	spec := excludes.DefaultPolicySpec()
	spec.Patterns = []string{"generated/"}
	ctx := Scan(ScanInput{RootPath: root, Exclusions: &spec})

	require.Empty(t, ctx.Errors)
	require.NotNil(t, ctx.ExclusionPolicy)
	require.Empty(t, ctx.PackageIndex.PackageToDirs("generated"))
	require.Len(t, ctx.ProjectIndex.Projects(), 1)
}

func TestScanWithPolicyReusesProvidedPolicy(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/app\n")
	writeContextTestFile(t, root, "src/main.go", "package main\n")

	spec := excludes.DefaultPolicySpec()
	policy, err := spec.Build(root, nil)
	require.NoError(t, err)

	ctx := ScanWithPolicy(ScanInput{RootPath: root}, policy)
	require.Empty(t, ctx.Errors)
	require.Same(t, policy, ctx.ExclusionPolicy)
	require.Contains(t, ctx.PackageIndex.PackageToDirs("main"), "src")
}

func TestScanWithPolicyRejectsNilPolicy(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/app\n")

	ctx := ScanWithPolicy(ScanInput{RootPath: root}, nil)
	require.Len(t, ctx.Errors, 1)
	require.Contains(t, ctx.Errors[0].Error(), "exclusion policy is nil")
	require.Nil(t, ctx.PackageIndex)
	require.Nil(t, ctx.ProjectIndex)
}

func TestScanWithPolicyRejectsPolicyFromAnotherRoot(t *testing.T) {
	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	writeContextTestFile(t, firstRoot, "go.mod", "module example.com/first\n")
	writeContextTestFile(t, secondRoot, "go.mod", "module example.com/second\n")

	policy, err := excludes.DefaultPolicySpec().Build(firstRoot, nil)
	require.NoError(t, err)
	ctx := ScanWithPolicy(ScanInput{RootPath: secondRoot}, policy)

	require.Len(t, ctx.Errors, 1)
	require.Contains(t, ctx.Errors[0].Error(), "does not match repository root")
}

func TestScanLayoutBuildsRepositoryScopedPolicy(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", "module example.com/app\n")
	writeContextTestFile(t, root, "generated/output.go", "package generated\n")

	spec := excludes.DefaultPolicySpec()
	spec.Patterns = []string{"generated/"}
	layout := ScanLayout(ScanInput{RootPath: root, Exclusions: &spec})

	require.Empty(t, layout.Errors)
	require.Len(t, layout.Repos, 1)
	policy := layout.Repos[0].ExclusionPolicy
	require.NotNil(t, policy)
	matched, err := policy.Match(filepath.Join(root, "generated/output.go"), false)
	require.NoError(t, err)
	require.True(t, matched)
}

func TestScanLayoutTreatsLocalGoReplaceAsProjectOnly(t *testing.T) {
	root := t.TempDir()
	writeContextTestFile(t, root, "go.mod", `module example.com/parent

require example.com/lib v0.0.0
replace example.com/lib => ./third_party/lib
`)
	writeContextTestFile(t, root, "main.go", "package main\n")
	writeContextTestFile(t, root, "third_party/lib/go.mod", "module example.com/lib\n")
	writeContextTestFile(t, root, "third_party/lib/lib.go", "package lib\n")

	layout := ScanLayout(ScanInput{RootPath: root})

	require.Empty(t, layout.Errors)
	require.False(t, layout.IsWorkspace)
	require.Len(t, layout.Repos, 1)
	require.Equal(t, "example.com/parent|.", layout.Repos[0].Repo.RepoPrefix)

	project, ok := layout.Repos[0].ProjectIndex.LookupRelPath("third_party/lib/lib.go")
	require.True(t, ok)
	require.Equal(t, "third_party/lib", project.ID)
	require.Equal(t, "third_party/lib", project.RelRoot)
	require.Len(t, layout.Repos[0].Manifests, 1)
	require.Equal(t, "./third_party/lib", layout.Repos[0].Manifests[0].Replace)
}

func writeContextTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
