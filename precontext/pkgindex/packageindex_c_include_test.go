package pkgindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPackageIndexCIncludeProject 验证 C/C++ include 路径索引。
func TestPackageIndexCIncludeProject(t *testing.T) {
	dir := t.TempDir()

	writeCIncludeFile(t, dir, "common/vuln_child.h", "void exec_child();\n")
	writeCIncludeFile(t, dir, "include/common/vuln_parent.hpp", "void exec_parent();\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("common.vuln_child")
	assert.Contains(t, dirs, "common")

	dirs = idx.PackageToDirs("common.vuln_parent")
	assert.Contains(t, dirs, "include/common")

	resolved, ok := idx.Resolve(".", "common/vuln_child.h")
	assert.True(t, ok)
	assert.Equal(t, "common", resolved)

	resolved, ok = idx.Resolve(".", "common/vuln_parent.hpp")
	assert.True(t, ok)
	assert.Equal(t, "include/common", resolved)
}

// writeCIncludeFile 写入 C/C++ 测试源文件。
func writeCIncludeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}
