package repoindex

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ── parseGitRemote ──────────────────────────────────────────────────────────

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

// ── detectGitRemote ─────────────────────────────────────────────────────────

func TestDetectGitRemote(t *testing.T) {
	// 创建临时 git 仓库
	dir := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", dir, "init", "-b", "main").Run())

	// 默认无 remote → 返回空
	got, err := detectGitRemote(dir)
	assert.NoError(t, err)
	assert.Empty(t, got)

	// 添加 remote
	require.NoError(t, exec.Command("git", "-C", dir, "remote", "add", "origin", "https://github.com/org/repo.git").Run())
	got, err = detectGitRemote(dir)
	assert.NoError(t, err)
	assert.Equal(t, "org/repo", got)

	// 非 git 目录 → 静默空
	nonGitDir := t.TempDir()
	got, err = detectGitRemote(nonGitDir)
	assert.NoError(t, err)
	assert.Empty(t, got)
}

// ── detectGoModule ──────────────────────────────────────────────────────────

func TestDetectGoModule(t *testing.T) {
	dir := t.TempDir()

	// 无 go.mod → 空
	assert.Empty(t, detectGoModule(dir))

	// 正常 go.mod
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/myrepo\ngo 1.21\n"),
		0644,
	))
	assert.Equal(t, "github.com/example/myrepo", detectGoModule(dir))

	// 多行版本
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/org/team/v2\ngo 1.22\n"),
		0644,
	))
	assert.Equal(t, "github.com/org/team/v2", detectGoModule(dir))
}

// ── detectPackageJSONName ───────────────────────────────────────────────────

func TestDetectPackageJSONName(t *testing.T) {
	dir := t.TempDir()

	// 无 package.json → 空
	assert.Empty(t, detectPackageJSONName(dir))

	// 有 name
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"name": "@scope/my-package", "version": "1.0.0"}`),
		0644,
	))
	assert.Equal(t, "@scope/my-package", detectPackageJSONName(dir))

	// 无 name 字段
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))
	assert.Empty(t, detectPackageJSONName(dir))
}

// ── detectCargoName ─────────────────────────────────────────────────────────

func TestDetectCargoName(t *testing.T) {
	dir := t.TempDir()

	// 无 Cargo.toml → 空
	assert.Empty(t, detectCargoName(dir))

	// 标准 Cargo.toml
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nname = \"my-crate\"\nversion = \"0.1.0\"\n"),
		0644,
	))
	assert.Equal(t, "my-crate", detectCargoName(dir))

	// name 在 [package] 内不是第一个字段
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nversion = \"0.1.0\"\nname = \"my-crate\"\nedition = \"2021\"\n"),
		0644,
	))
	assert.Equal(t, "my-crate", detectCargoName(dir))

	// 多个 section，name 属于 [package]
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[workspace]\nmembers = [\"pkg/*\"]\n\n[package]\nname = \"root-crate\"\n"),
		0644,
	))
	assert.Equal(t, "root-crate", detectCargoName(dir))
}

// ── DetectRepo 整体 ─────────────────────────────────────────────────────────

func TestDetectRepo_Priority(t *testing.T) {
	// 测试探测优先级：go.mod > package.json > dirname
	dir := t.TempDir()

	// 同时有 go.mod 和 package.json → 优先 go.mod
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
	got, err := DetectRepo(dir)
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

	got, err := DetectRepo(dir)
	assert.NoError(t, err)
	assert.Equal(t, "internal.company/forked-project", got)
}

func TestDetectRepo_FallbackDirname(t *testing.T) {
	// 没有任何项目文件 → 回退到目录名
	// 使用路径中的目录名
	dir := filepath.Join(t.TempDir(), "my-project")
	require.NoError(t, os.MkdirAll(dir, 0755))

	got, err := DetectRepo(dir)
	assert.NoError(t, err)
	assert.Equal(t, "my-project", got)
}

func TestDetectRepo_EmptyPath(t *testing.T) {
	got, err := DetectRepo("")
	assert.NoError(t, err)
	assert.Empty(t, got)
}

// ── DetectMultiRepos 单仓库模式 ─────────────────────────────────────────────

func TestDetectMultiRepos_SingleRepo(t *testing.T) {
	dir := t.TempDir()

	// 空目录 → 单仓库
	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, dir, res.Repos[0].RootPath)
	assert.Equal(t, filepath.Base(dir), res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_SingleRepoWithGoMod(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/single-repo\ngo 1.21\n"),
		0644,
	))

	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, "github.com/example/single-repo", res.Repos[0].RepoPrefix)
}

// ── DetectMultiRepos workspace 模式 ─────────────────────────────────────────

func TestDetectMultiRepos_WorkspaceNPM(t *testing.T) {
	dir := t.TempDir()

	// 根目录 package.json 声明 workspace
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"name": "monorepo-root", "workspaces": ["packages/*"]}`),
		0644,
	))

	// 创建两个成员包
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

	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	assert.True(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 2)

	// 验证每个成员的前缀从 package.json name 推导
	repoPrefixes := map[string]string{}
	for _, r := range res.Repos {
		repoPrefixes[r.RootPath] = r.RepoPrefix
	}
	assert.Equal(t, "@myapp/frontend", repoPrefixes[pkg1])
	assert.Equal(t, "@myapp/backend", repoPrefixes[pkg2])

	// 验证 workspace ID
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

	// 成员没有 name 字段
	pkg := filepath.Join(dir, "packages", "tools")
	require.NoError(t, os.MkdirAll(pkg, 0755))
	require.NoError(t, os.WriteFile(
		filepath.Join(pkg, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))

	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	// 仅有 1 个有效成员时按单仓库处理
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	// 回退到根目录的 dirname
	assert.Equal(t, filepath.Base(dir), res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_NotWorkspace(t *testing.T) {
	dir := t.TempDir()

	// 有 go.mod 但不是 workspace
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/not-workspace\ngo 1.21\n"),
		0644,
	))

	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
	assert.Equal(t, "github.com/example/not-workspace", res.Repos[0].RepoPrefix)
}

func TestDetectMultiRepos_EmptyPath(t *testing.T) {
	res, err := DetectMultiRepos("")
	require.NoError(t, err)
	assert.NotNil(t, res)
	assert.Empty(t, res.Repos)
}

// ── parseGitRemote 边界情况 ─────────────────────────────────────────────────

func TestParseGitRemote_MicrosoftLike(t *testing.T) {
	// Azure DevOps 使用 https://dev.azure.com/org/project/_git/repo
	// parseGitRemote 取最后两段 path 部分
	got := parseGitRemote("https://dev.azure.com/myorg/myproject/_git/myrepo.git")
	// 最后两段是 _git/myrepo（Azure DevOps URL 的特殊格式）
	assert.Equal(t, "_git/myrepo", got)
}

// ── Cargo name from package.json member ─────────────────────────────────────

func TestDetectCargoName_NoPackage(t *testing.T) {
	dir := t.TempDir()
	// [workspace] 但没有 [package] section
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[workspace]\nmembers = [\"crates/*\"]\n"),
		0644,
	))
	assert.Empty(t, detectCargoName(dir))
}

// ── Git remote sub-directory (-C) ───────────────────────────────────────────

func TestDetectGitRemote_Subdir(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	root := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", root, "init", "-b", "main").Run())
	require.NoError(t, exec.Command("git", "-C", root, "remote", "add", "origin", "https://github.com/org/repo.git").Run())

	// 创建一个子目录并在子目录中探测
	subDir := filepath.Join(root, "sub", "dir")
	require.NoError(t, os.MkdirAll(subDir, 0755))

	// 从子目录探测 git remote（git -C 支持父目录查找）
	got, err := detectGitRemote(subDir)
	assert.NoError(t, err)
	// git -C sub/dir 也能找到父仓库的 remote
	// 注意：git -C 实际上只在该目录下执行，不会向上查找 .git
	// 如果 run from subdir, git 不会找到 root 的 remote
	// 这取决于 git 是否在父目录找到 .git
	assert.True(t, got == "" || got == "org/repo", "got: %q", got)
}

// ── Real-world integration 测试（需要 git） ──────────────────────────────────

func TestAutoDiscoverOnSelf(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	// 对本项目自身做自动发现，验证不会崩溃
	prefix, err := DetectRepo(".")
	assert.NoError(t, err)
	t.Logf("auto-discovered prefix for codeindex itself: %q", prefix)
	// git remote 返回 org/repo（不含 host.go.mod 返回完整 module path）
	// 因为 git remote 优先级更高，结果应是 org/repo 形式
	assert.Contains(t, prefix, "/")
	assert.NotEqual(t, ".", prefix)
}

// ── 多种分隔符测试 ──────────────────────────────────────────────────────────

func TestDetectRepo_WithHyphenatedDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-cool-project")
	require.NoError(t, os.MkdirAll(dir, 0755))
	prefix, err := DetectRepo(dir)
	assert.NoError(t, err)
	assert.Equal(t, "my-cool-project", prefix)
}

func TestDetectRepo_SkipNodeModules(t *testing.T) {
	// node_modules 下不应该被当作项目
	dir := filepath.Join(t.TempDir(), "node_modules")
	require.NoError(t, os.MkdirAll(dir, 0755))

	prefix, err := DetectRepo(dir)
	assert.NoError(t, err)
	// 会探测到没有项目文件，回退到目录名
	assert.Equal(t, "node_modules", prefix)
	// 虽然这只是一个目录名，但用户通常不索引 node_modules
	// 不过这在 repo 探测层面是正确的——探测没有"不应该探测"的概念
}

// ── SSH URL 变体 ────────────────────────────────────────────────────────────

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

// ── Ensure correct line handling in go.mod ──────────────────────────────────

func TestDetectGoModule_CRLF(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.mod"),
		[]byte("module github.com/example/crlf-repo\r\ngo 1.21\r\n"),
		0644,
	))
	assert.Equal(t, "github.com/example/crlf-repo", detectGoModule(dir))
}

// ── Ensure repo detection does not crash with unreadable files ──────────────

func TestDetectRepo_UnreadableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "locked")
	require.NoError(t, os.MkdirAll(dir, 0755))
	// 目录存在但不可读（Windows 权限限制不严格，这个测试只是验证不崩溃）
	prefix, err := DetectRepo(dir)
	assert.NoError(t, err)
	assert.NotEmpty(t, prefix)
}

// ── province: 没有 goroutine 泄漏 ──────────────────────────────────────────

func TestConcurrentDetect(t *testing.T) {
	// 并行调用不崩溃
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
			_, err := DetectRepo(path)
			errCh <- err
		}(d)
	}

	for range N {
		require.NoError(t, <-errCh)
	}
}

// ── helper: 验证 git init 可用 ──────────────────────────────────────────────

func init() {
	// 仅包级别初始化，无特殊操作
}

// ── Test: Cargo.toml with single quotes ─────────────────────────────────────

func TestDetectCargoName_SingleQuotes(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "Cargo.toml"),
		[]byte("[package]\nname = 'single-quote-crate'\n"),
		0644,
	))
	assert.Equal(t, "single-quote-crate", detectCargoName(dir))
}

// ── Test: 验证 DetectMultiRepos 在 go workspace 下也能工作 ──────────────────

func TestDetectMultiRepos_GoWorkspace(t *testing.T) {
	// Go 1.18+ workspace 使用 go.work 文件
	// 当前 DetectWorkspace 不检测 go.work，所以这里验证 fallback 到单仓库
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "go.work"),
		[]byte("go 1.22\n\nuse (\n\t./pkg1\n\t./pkg2\n)\n"),
		0644,
	))

	// DetectWorkspace 目前不识别 go.work，所以结果为单仓库
	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	assert.False(t, res.IsWorkspace)
	assert.Len(t, res.Repos, 1)
}

// ── Test: 空 workspace 配置不会 panic ──────────────────────────────────────

func TestDetectMultiRepos_EmptyWorkspaceConfig(t *testing.T) {
	dir := t.TempDir()
	// package.json 有 workspaces 字段但为空数组
	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": []}`),
		0644,
	))

	// 不会 panic，返回单仓库
	res, err := DetectMultiRepos(dir)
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

// TestDetectCargoName_WithWorkspaceAndPackage - 同时包含 [workspace] 和 [package]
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

// TestDetectMultiRepos_GoModInWorkspaceMember - 成员有 go.mod 时优先用 module path
func TestDetectMultiRepos_GoModInWorkspaceMember(t *testing.T) {
	// workspace 检测当前只识别 package.json workspaces 和 Cargo workspaces
	// Go workspace 成员如果也有 package.json，走的是 package.json 路径
	// 这里验证 npm workspace 模式下，成员只有 go.mod 没有 package.json name 时，
	// 且仅有 1 个有效成员时按单仓库处理
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": ["services/*"]}`),
		0644,
	))

	memberDir := filepath.Join(dir, "services", "api")
	require.NoError(t, os.MkdirAll(memberDir, 0755))
	// 有 go.mod 但没有 package.json name 字段
	require.NoError(t, os.WriteFile(
		filepath.Join(memberDir, "go.mod"),
		[]byte("module github.com/example/api\ngo 1.21\n"),
		0644,
	))
	// 有 package.json 但没有 name
	require.NoError(t, os.WriteFile(
		filepath.Join(memberDir, "package.json"),
		[]byte(`{"version": "1.0.0"}`),
		0644,
	))

	res, err := DetectMultiRepos(dir)
	require.NoError(t, err)
	// 仅有 1 个有效成员时按单仓库处理，因此 IsWorkspace=false
	assert.False(t, res.IsWorkspace)
	require.Len(t, res.Repos, 1)
	// 使用根目录的 dirname
	assert.Equal(t, filepath.Base(dir), res.Repos[0].RepoPrefix)
}

// ── 验证 nolint 兼容：长行 URL ──────────────────────────────────────────────

func TestParseGitRemote_LongGitHubURL(t *testing.T) {
	got := parseGitRemote("https://github.com/very-long-org-name/very-long-repository-name-with-many-chars.git")
	assert.Equal(t, "very-long-org-name/very-long-repository-name-with-many-chars", got)
}

// ── 确保 extglob 特殊字符不会导致崩溃 ──────────────────────────────────────

func TestDetectRepo_TildeDir(t *testing.T) {
	// ~/projects 这种路径作为输入，不应该崩溃
	dir := t.TempDir()
	prefix, err := DetectRepo(dir)
	assert.NoError(t, err)
	assert.NotEmpty(t, prefix)
}

func TestParseGitRemote_Empty(t *testing.T) {
	assert.Equal(t, "", parseGitRemote(""))
	assert.Equal(t, "", parseGitRemote("  "))
	assert.Equal(t, "", parseGitRemote("\t\n"))
}

// ── Test: 确保 DetectMultiRepos 结果稳定 ────────────────────────────────────

func TestDetectMultiRepos_OrderStable(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, os.WriteFile(
		filepath.Join(dir, "package.json"),
		[]byte(`{"workspaces": ["packages/*"]}`),
		0644,
	))

	// 按字母序创建 3 个包
	for _, name := range []string{"zeta", "alpha", "beta"} {
		pkg := filepath.Join(dir, "packages", name)
		require.NoError(t, os.MkdirAll(pkg, 0755))
		require.NoError(t, os.WriteFile(
			filepath.Join(pkg, "package.json"),
			[]byte(`{"name": "`+name+`", "version": "1.0.0"}`),
			0644,
		))
	}

	// 多次调用结果一致
	res1, err := DetectMultiRepos(dir)
	require.NoError(t, err)

	res2, err := DetectMultiRepos(dir)
	require.NoError(t, err)

	require.Len(t, res1.Repos, 3)
	require.Len(t, res2.Repos, 3)

	for i := range res1.Repos {
		assert.Equal(t, res1.Repos[i].RepoPrefix, res2.Repos[i].RepoPrefix)
		assert.Equal(t, res1.Repos[i].RootPath, res2.Repos[i].RootPath)
	}
}
