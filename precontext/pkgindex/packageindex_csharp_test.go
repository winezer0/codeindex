package pkgindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPackageIndexCSharpProject 验证 C# namespace 声明索引。
func TestPackageIndexCSharpProject(t *testing.T) {
	dir := t.TempDir()

	writeCSharpFile(t, dir, "src/App/Services/UserService.cs",
		"using System;\nnamespace App.Services;\npublic class UserService {}\n")
	writeCSharpFile(t, dir, "src/App/Controllers/UserController.cs",
		"namespace App.Controllers {\npublic class UserController {}\n}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("App.Services")
	assert.Contains(t, dirs, "src/App/Services")

	dirs = idx.PackageToDirs("App.Controllers")
	assert.Contains(t, dirs, "src/App/Controllers")

	resolved, ok := idx.Resolve(".", "using App.Services")
	assert.True(t, ok)
	assert.Equal(t, "src/App/Services", resolved)
}

// writeCSharpFile 写入 C# 测试源文件。
func writeCSharpFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}
