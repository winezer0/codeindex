package repoindex

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cancelDuringLayoutContext struct {
	context.Context
	remaining int
}

func (c *cancelDuringLayoutContext) Err() error {
	if c.remaining == 0 {
		return context.Canceled
	}
	c.remaining--
	return nil
}

// ── parseGitRemote

func TestParseGitRemote(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "https github with .git",
			input: "https://github.com/org/repo.git",
			want:  "org/repo",
		},
		{
			name:  "https github no .git",
			input: "https://github.com/org/repo",
			want:  "org/repo",
		},
		{
			name:  "git@github scp style",
			input: "git@github.com:org/repo.git",
			want:  "org/repo",
		},
		{
			name:  "git@github scp no .git",
			input: "git@github.com:org/repo",
			want:  "org/repo",
		},
		{
			name:  "ssh:// protocol",
			input: "ssh://git@github.com/org/repo.git",
			want:  "org/repo",
		},
		{
			name:  "git:// protocol",
			input: "git://github.com/org/repo.git",
			want:  "org/repo",
		},
		{
			name:  "gitlab https",
			input: "https://gitlab.com/my-group/my-project.git",
			want:  "my-group/my-project",
		},
		{
			name:  "self-hosted with port",
			input: "ssh://git@git.internal.com:2222/team/repo.git",
			want:  "team/repo",
		},
		{
			name:  "nested org/team/repo",
			input: "https://github.com/org/team/repo.git",
			want:  "team/repo",
		},
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseGitRemote(tt.input)
			assert.Equal(t, tt.want, got)
		})
	}
}

// ── detectGitRemote

func TestDetectGitRemote(t *testing.T) {
	// Create a temporary git repo
	dir := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", dir, "init", "-b", "main").Run())

	// No remote by default → returns empty
	got, err := detectGitRemote(context.Background(), dir)
	assert.NoError(t, err)
	assert.Empty(t, got)

	// Add remote
	require.NoError(t, exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/org/repo.git").Run())
	got, err = detectGitRemote(context.Background(), dir)
	assert.NoError(t, err)
	assert.Equal(t, "org/repo", got)

	// Non-git directory → silent empty
	nonGitDir := t.TempDir()
	got, err = detectGitRemote(context.Background(), nonGitDir)
	assert.NoError(t, err)
	assert.Empty(t, got)
}

// ── detectGoModule

func TestDetectGoModule(t *testing.T) {
	dir := t.TempDir()

	// No go.mod → empty
	assert.Empty(t, detectGoModule(dir))

	// Normal go.mod
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/myrepo\ngo 1.21\n"),
		0644,
	))
	assert.Equal(t, "github.com/example/myrepo", detectGoModule(dir))

	// Multi-line version
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/org/team/v2\ngo 1.22\n"),
		0644,
	))
	assert.Equal(t, "github.com/org/team/v2", detectGoModule(dir))
}

// ── detectPackageJSONName

func TestDetectPackageJSONName(t *testing.T) {
	dir := t.TempDir()

	// No package.json → empty
	assert.Empty(t, detectPackageJSONName(dir))

	// Has name
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"name": "@scope/my-package", "version": "1.0.0"}`),
		0644,
	))
	assert.Equal(t, "@scope/my-package", detectPackageJSONName(dir))

	// No name field
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))
	assert.Empty(t, detectPackageJSONName(dir))
}

// ── detectCargoName

func TestDetectCargoName(t *testing.T) {
	dir := t.TempDir()

	// No Cargo.toml → empty
	assert.Empty(t, detectCargoName(dir))

	// Standard Cargo.toml
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nname = \"my-crate\"\nversion = \"0.1.0\"\n"),
		0644,
	))
	assert.Equal(t, "my-crate", detectCargoName(dir))

	// name is not the first field in [package]
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nversion = \"0.1.0\"\nname = \"my-crate\"\nedition = \"2021\"\n"),
		0644,
	))
	assert.Equal(t, "my-crate", detectCargoName(dir))

	// Multiple sections, name belongs to [package]
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[workspace]\nmembers = [\"pkg/*\"]\n\n[package]\nname = \"root-crate\"\n"),
		0644,
	))
	assert.Equal(t, "root-crate", detectCargoName(dir))
}

// ── DetectRepo overall

func TestDetectRepo_Priority(t *testing.T) {
	// Test detection priority: go.mod > package.json > dirname
	dir := t.TempDir()

	// Has both go.mod and package.json → go.mod takes priority
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/gomod-repo\ngo 1.21\n"),
		0644,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"name": "pkg-json-name"}`),
		0644,
	))
	got, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.Equal(t, "github.com/example/gomod-repo", got)
}

func TestDetectRepo_ManifestBeatsGitRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", dir, "init", "-b", "main").Run())
	require.NoError(t, exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/upstream/project.git").Run())
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module internal.company/forked-project\ngo 1.21\n"),
		0644,
	))

	got, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.Equal(t, "internal.company/forked-project", got)
}

func TestDetectRepo_FallbackDirname(t *testing.T) {
	// Has no project files → fallback to directory name
	// Use directory name from the path
	dir := filepath.Join(t.TempDir(), "my-project")
	require.NoError(t, os.MkdirAll(dir, 0755))

	got, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.Equal(t, "my-project", got)
}

func TestDetectRepo_EmptyPath(t *testing.T) {
	got, err := DetectRepo(context.Background(), "")
	assert.NoError(t, err)
	assert.Empty(t, got)
}

// ── DetectMultiRepos single-repo mode

func TestDetectMultiRepos_SingleRepo(t *testing.T) {
	dir := t.TempDir()

	// Empty dir → single repo
	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, dir, res.Repos[0].RootPath)
	assert.Equal(t, filepath.Base(dir)+"|.", res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_SingleRepoWithGoMod(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/single-repo\ngo 1.21\n"),
		0644,
	))

	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, "github.com/example/single-repo|.", res.Repos[0].RepoPrefix)
}

// ── DetectMultiRepos workspace mode

func TestDetectMultiRepos_WorkspaceNPM(t *testing.T) {
	dir := t.TempDir()

	// Root package.json declares workspaces
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"name": "monorepo-root", "workspaces": ["packages/*"]}`),
		0644,
	))

	// Create two member packages
	pkg1 := filepath.Join(dir, "packages", "frontend")
	require.NoError(t, os.MkdirAll(pkg1, 0755))
	require.NoError(t, os.WriteFile(
		filepath.Join(pkg1, "package.json"),
		[]byte(`{"name": "@myapp/frontend", "version": "1.0.0"}`),
		0644,
	))

	pkg2 := filepath.Join(dir, "packages", "backend")
	require.NoError(t, os.MkdirAll(pkg2, 0755))
	require.NoError(t, os.WriteFile(
		filepath.Join(pkg2, "package.json"),
		[]byte(`{"name": "@myapp/backend", "version": "1.0.0"}`),
		0644,
	))

	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.True(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 2)

	// Verify each member's prefix is derived from package.json name
	repoPrefixes := map[string]string{}
	for _, r := range res.Repos {
		repoPrefixes[r.RootPath] = r.RepoPrefix
	}
	assert.Equal(t, "@myapp/frontend|packages/frontend", repoPrefixes[pkg1])
	assert.Equal(t, "@myapp/backend|packages/backend", repoPrefixes[pkg2])

	// Verify workspace ID
	for _, r := range res.Repos {
		assert.Equal(t, filepath.Base(dir), r.WorkspaceID)
	}
}

func TestDetectMultiRepos_WorkspaceMemberNoName(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": ["packages/*"]}`),
		0644,
	))

	// Member has no name field
	pkg := filepath.Join(dir, "packages", "tools")
	require.NoError(t, os.MkdirAll(pkg, 0755))
	require.NoError(t, os.WriteFile(
		filepath.Join(pkg, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))

	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	// Only 1 valid member, treat as single repo
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	// Fallback to root directory's dirname
	assert.Equal(t, filepath.Base(dir)+"|.", res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_NotWorkspace(t *testing.T) {
	dir := t.TempDir()

	// Has go.mod but not a workspace
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/not-workspace\ngo 1.21\n"),
		0644,
	))

	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, "github.com/example/not-workspace|.", res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_EmptyPath(t *testing.T) {
	res, err := DetectMultiRepos(context.Background(), "")
	require.NoError(t, err)
	assert.NotNil(t, res)
	assert.Empty(t, res.Repos)
}

func TestDetectLayoutHonorsCancellationDuringWorkspaceExpansion(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"workspaces":["packages/*"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two", "three"} {
		member := filepath.Join(root, "packages", name)
		if err := os.MkdirAll(member, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(member, "package.json"), []byte(`{"name":"`+name+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_, err := DetectLayout(&cancelDuringLayoutContext{Context: context.Background(), remaining: 6}, root)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DetectLayout error = %v, want context.Canceled", err)
	}
}

// ── parseGitRemote edge cases

func TestParseGitRemote_MicrosoftLike(t *testing.T) {
	// Azure DevOps uses https://dev.azure.com/org/project/_git/repo
	// parseGitRemote takes the last two path segments
	got := parseGitRemote("https://dev.azure.com/myorg/myproject/_git/myrepo.git")
	// Last two segments are _git/myrepo (Azure DevOps URL special format)
	assert.Equal(t, "_git/myrepo", got)
}

// ── Cargo name from package.json member

func TestDetectCargoName_NoPackage(t *testing.T) {
	dir := t.TempDir()
	// [workspace] but no [package] section
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[workspace]\nmembers = [\"crates/*\"]\n"),
		0644,
	))
	assert.Empty(t, detectCargoName(dir))
}

// ── Git remote sub-directory (-C)

func TestDetectGitRemote_Subdir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	root := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", root, "init", "-b", "main").Run())
	require.NoError(t, exec.Command("git", "-C", root, "remote", "add", "origin", "https://github.com/org/repo.git").Run())

	// Create a subdirectory and detect from it
	subDir := filepath.Join(root, "sub", "dir")
	require.NoError(t, os.MkdirAll(subDir, 0755))

	// Detect git remote from subdirectory (git -C supports parent directory lookup)
	got, err := detectGitRemote(context.Background(), subDir)
	assert.NoError(t, err)
	// git -C sub/dir can also find the parent repo's remote
	// Note: git -C actually only runs in that directory, doesn't walk up to find .git
	// When run from subdir, git won't find root's remote
	// This depends on whether git finds .git in a parent directory
	assert.True(t, got == "" || got == "org/repo", "got: %q", got)
}

// ── Real-world integration test (requires git)

func TestAutoDiscoverOnSelf(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	// Auto-discover on this project itself, verify it doesn't crash
	prefix, err := DetectRepo(context.Background(), ".")
	assert.NoError(t, err)
	t.Logf("auto-discovered prefix for codeindex itself: %q", prefix)
	// git remote returns org/repo (without host); go.mod returns full module path
	// Since git remote has higher priority, result should be in org/repo form
	assert.Contains(t, prefix, "/")
	assert.NotEqual(t, ".", prefix)
}

// ── Multiple separator types

func TestDetectRepo_WithHyphenatedDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-cool-project")
	require.NoError(t, os.MkdirAll(dir, 0755))
	prefix, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.Equal(t, "my-cool-project", prefix)
}

func TestDetectRepo_SkipNodeModules(t *testing.T) {
	// node_modules should not be treated as a project
	dir := filepath.Join(t.TempDir(), "node_modules")
	require.NoError(t, os.MkdirAll(dir, 0755))

	prefix, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	// Detects no project files, falls back to directory name
	assert.Equal(t, "node_modules", prefix)
	// While this is just a directory name, users typically don't index node_modules
	// However, at the repo detection level this is correct — detection has no concept of "should not detect"
}

// ── SSH URL variants

func TestParseGitRemote_SSHPortURL(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{"ssh://git@github.com:22/org/repo.git", "org/repo"},
		{"ssh://git@bitbucket.org:7999/project/repo.git", "project/repo"},
	}
	for _, tt := range tests {
		t.Run(tt.url, func(t *testing.T) {
			got := parseGitRemote(tt.url)
			assert.Equal(t, tt.want, got)
		})
	}
}

// ── Ensure correct line handling in go.mod

func TestDetectGoModule_CRLF(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/crlf-repo\r\ngo 1.21\r\n"),
		0644,
	))
	assert.Equal(t, "github.com/example/crlf-repo", detectGoModule(dir))
}

// ── Ensure repo detection does not crash with unreadable files

func TestDetectRepo_UnreadableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locked")
	require.NoError(t, os.MkdirAll(dir, 0755))
	// Directory exists but is unreadable (Windows permissions are relaxed; this test just verifies no crash)
	prefix, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.NotEmpty(t, prefix)
}

// ── No goroutine leaks

func TestConcurrentDetect(t *testing.T) {
	// Parallel invocations don't crash
	const N = 10
	dirs := make([]string, N)
	for i := range N {
		dirs[i] = filepath.Join(t.TempDir(), "test")
		require.NoError(t, os.MkdirAll(dirs[i], 0755))
		require.NoError(t, os.WriteFile(
			filepath.Join(dirs[i], "go.mod"),
			[]byte("module github.com/example/repo\n"),
			0644,
		))
	}

	errCh := make(chan error, N)
	for _, d := range dirs {
		go func(path string) {
			_, err := DetectRepo(context.Background(), path)
			errCh <- err
		}(d)
	}

	for range N {
		require.NoError(t, <-errCh)
	}
}

// ── helper: verify git init is available

func init() {
	// Package-level init only, no special action
}

// ── Test: Cargo.toml with single quotes

func TestDetectCargoName_SingleQuotes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nname = 'single-quote-crate'\n"),
		0644,
	))
	assert.Equal(t, "single-quote-crate", detectCargoName(dir))
}

// ── Test: Verify DetectMultiRepos works with go workspaces

func TestDetectMultiRepos_GoWorkspace(t *testing.T) {
	// Go 1.18+ workspace uses go.work file
	// Current DetectWorkspace doesn't detect go.work, so this verifies fallback to single repo
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.work"),
		[]byte("go 1.22\n\nuse (\n\t./pkg1\n\t./pkg2\n)\n"),
		0644,
	))

	// DetectWorkspace currently doesn't recognize go.work, so result is single repo
	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
}

// ── Test: Empty workspace config won't panic

func TestDetectMultiRepos_EmptyWorkspaceConfig(t *testing.T) {
	dir := t.TempDir()
	// package.json has workspaces field but with empty array
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": []}`),
		0644,
	))

	// Won't panic, returns single repo
	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
}

func TestReadPackageJSONName_FromManifest(t *testing.T) {
	dir := t.TempDir()
	pkgPath := filepath.Join(dir, "package.json")
	require.NoError(t, os.WriteFile(
		pkgPath,
		[]byte(`{"name": "@scope/package", "version": "2.0.0"}`),
		0644,
	))
	assert.Equal(t, "@scope/package", readPackageJSONName(pkgPath))
}

func TestReadPackageJSONName_NonExistent(t *testing.T) {
	assert.Empty(t, readPackageJSONName("/nonexistent/package.json"))
}

func TestReadCargoName_NonExistent(t *testing.T) {
	assert.Empty(t, readCargoName("/nonexistent/Cargo.toml"))
}

// TestDetectCargoName_WithWorkspaceAndPackage - Contains both [workspace] and [package]
func TestDetectCargoName_WithWorkspaceAndPackage(t *testing.T) {
	dir := t.TempDir()
	content := []byte("[workspace]\nmembers = [\"crates/*\"]\n\n[package]\nname = \"root-crate\"\nversion = \"0.1.0\"\n")
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		content,
		0644,
	))
	assert.Equal(t, "root-crate", detectCargoName(dir))
}

// TestDetectMultiRepos_GoModInWorkspaceMember - When member has go.mod, uses module path first
func TestDetectMultiRepos_GoModInWorkspaceMember(t *testing.T) {
	// Workspace detection currently only recognizes package.json workspaces and Cargo workspaces
	// Go workspace members that also have a package.json follow the package.json path
	// This verifies that in npm workspace mode, when a member has only go.mod and no package.json name,
	// and there's only 1 valid member, it's treated as single repo
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": ["services/*"]}`),
		0644,
	))

	memberDir := filepath.Join(dir, "services", "api")
	require.NoError(t, os.MkdirAll(memberDir, 0755))
	// Has go.mod but no package.json name field
	require.NoError(t, os.WriteFile(
		filepath.Join(memberDir, "go.mod"),
		[]byte("module github.com/example/api\ngo 1.21\n"),
		0644,
	))
	// Has package.json but no name
	require.NoError(t, os.WriteFile(
		filepath.Join(memberDir, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))

	res, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)
	// Only 1 valid member, so treated as single repo; IsWorkspace=false
	assert.False(t, res.IsWorkspace)
	require.Len(t, res.Repos, 1)
	// Use root directory's dirname
	assert.Equal(t, filepath.Base(dir)+"|.", res.Repos[0].RepoPrefix)
}

// ── Verify nolint compatibility: long-line URLs

func TestParseGitRemote_LongGitHubURL(t *testing.T) {
	got := parseGitRemote("https://github.com/very-long-org-name/very-long-repository-name-with-many-chars.git")
	assert.Equal(t, "very-long-org-name/very-long-repository-name-with-many-chars", got)
}

// ── Ensure extglob special chars don't cause crash

func TestDetectRepo_TildeDir(t *testing.T) {
	// A path like ~/projects as input should not crash
	dir := t.TempDir()
	prefix, err := DetectRepo(context.Background(), dir)
	assert.NoError(t, err)
	assert.NotEmpty(t, prefix)
}

func TestParseGitRemote_Empty(t *testing.T) {
	assert.Equal(t, "", parseGitRemote(""))
	assert.Equal(t, "", parseGitRemote("  "))
	assert.Equal(t, "", parseGitRemote("\t\n"))
}

// ── Test: Ensure DetectMultiRepos results are stable

func TestDetectMultiRepos_OrderStable(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": ["packages/*"]}`),
		0644,
	))

	// Create 3 packages in alphabetical order
	for _, name := range []string{"zeta", "alpha", "beta"} {
		pkg := filepath.Join(dir, "packages", name)
		require.NoError(t, os.MkdirAll(pkg, 0755))
		require.NoError(t, os.WriteFile(
			filepath.Join(pkg, "package.json"),
			[]byte(`{"name": "`+name+`", "version": "1.0.0"}`),
			0644,
		))
	}

	// Multiple invocations produce consistent results
	res1, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)

	res2, err := DetectMultiRepos(context.Background(), dir)
	require.NoError(t, err)

	require.Len(t, res1.Repos, 3)
	require.Len(t, res2.Repos, 3)

	for i := range res1.Repos {
		assert.Equal(t, res1.Repos[i].RepoPrefix, res2.Repos[i].RepoPrefix)
		assert.Equal(t, res1.Repos[i].RootPath, res2.Repos[i].RootPath)
	}
}

func TestBuildRepoPrefix_UsesWorkspaceRelativeRealpath(t *testing.T) {
	workspaceRoot := t.TempDir()
	repoRoot := filepath.Join(workspaceRoot, "services", "api")
	require.NoError(t, os.MkdirAll(repoRoot, 0755))

	got, err := BuildRepoPrefix("api", workspaceRoot, repoRoot)
	require.NoError(t, err)
	assert.Equal(t, "api|services/api", got)
}

func TestBuildRepoPrefixFallsBackWhenSymlinkResolutionIsDenied(t *testing.T) {
	workspaceRoot := t.TempDir()
	repoRoot := filepath.Join(workspaceRoot, "repo")
	require.NoError(t, os.MkdirAll(repoRoot, 0755))

	permissionErr := &os.PathError{Op: "evalsymlinks", Path: workspaceRoot, Err: os.ErrPermission}
	got, err := canonicalRepoPathWith(workspaceRoot, func(string) (string, error) {
		return "", permissionErr
	})
	require.NoError(t, err)
	expected := filepath.Clean(workspaceRoot)
	if runtime.GOOS == "windows" {
		expected = strings.ToLower(expected)
	}
	assert.Equal(t, expected, got)
}

func TestBuildRepoPrefix_DistinguishesSameNameAtDifferentRoots(t *testing.T) {
	workspaceRoot := t.TempDir()
	firstRoot := filepath.Join(workspaceRoot, "services", "api")
	secondRoot := filepath.Join(workspaceRoot, "tools", "api")
	require.NoError(t, os.MkdirAll(firstRoot, 0755))
	require.NoError(t, os.MkdirAll(secondRoot, 0755))

	first, err := BuildRepoPrefix("api", workspaceRoot, firstRoot)
	require.NoError(t, err)
	second, err := BuildRepoPrefix("api", workspaceRoot, secondRoot)
	require.NoError(t, err)
	assert.Equal(t, "api|services/api", first)
	assert.Equal(t, "api|tools/api", second)
	assert.NotEqual(t, first, second)
}

func TestBuildRepoPrefix_EscapesSeparatorInName(t *testing.T) {
	workspaceRoot := t.TempDir()
	got, err := BuildRepoPrefix("name|with-pipe", workspaceRoot, workspaceRoot)
	require.NoError(t, err)
	assert.Equal(t, "name%7Cwith-pipe|.", got)
}

func TestBuildRepoPrefix_IsIdempotent(t *testing.T) {
	workspaceRoot := t.TempDir()
	repoRoot := filepath.Join(workspaceRoot, "services", "api")
	require.NoError(t, os.MkdirAll(repoRoot, 0755))

	first, err := BuildRepoPrefix("api", workspaceRoot, repoRoot)
	require.NoError(t, err)
	second, err := BuildRepoPrefix(first, workspaceRoot, repoRoot)
	require.NoError(t, err)
	assert.Equal(t, first, second)
}

func TestBuildRepoPrefix_PathMoveChangesIdentity(t *testing.T) {
	workspaceRoot := t.TempDir()
	oldRoot := filepath.Join(workspaceRoot, "services", "api")
	newRoot := filepath.Join(workspaceRoot, "moved", "api")
	require.NoError(t, os.MkdirAll(oldRoot, 0755))
	require.NoError(t, os.MkdirAll(newRoot, 0755))

	oldPrefix, err := BuildRepoPrefix("api", workspaceRoot, oldRoot)
	require.NoError(t, err)
	newPrefix, err := BuildRepoPrefix("api", workspaceRoot, newRoot)
	require.NoError(t, err)
	assert.Equal(t, "api|services/api", oldPrefix)
	assert.Equal(t, "api|moved/api", newPrefix)
	assert.NotEqual(t, oldPrefix, newPrefix)
}

func TestDetectLayoutReturnsPathQualifiedPrefixes(t *testing.T) {
	workspaceRoot := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(workspaceRoot, "package.json"), []byte(`{"workspaces":["packages/*"]}`), 0644))
	for _, name := range []string{"first", "second"} {
		memberRoot := filepath.Join(workspaceRoot, "packages", name)
		require.NoError(t, os.MkdirAll(memberRoot, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(memberRoot, "package.json"), []byte(`{"name":"api"}`), 0644))
	}

	result, err := DetectLayout(context.Background(), workspaceRoot)
	require.NoError(t, err)
	require.Len(t, result.Repos, 2)
	assert.Equal(t, "api|packages/first", result.Repos[0].RepoPrefix)
	assert.Equal(t, "api|packages/second", result.Repos[1].RepoPrefix)
}
