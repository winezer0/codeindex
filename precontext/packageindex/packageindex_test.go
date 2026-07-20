package packageindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPackageIndex_GoProject 验证 Go 项目的包名索引。
func TestPackageIndex_GoProject(t *testing.T) {
	dir := t.TempDir()

	// 创建 go.mod
	writeFile(t, dir, "go.mod", "module example.com/myapp\ngo 1.21\n")

	// 创建 Go 文件
	writeFile(t, dir, "main.go", "package main\nfunc main(){}\n")
	writeFile(t, dir, "internal/auth/handler.go", "package auth\nfunc Handle(){}\n")
	writeFile(t, dir, "internal/utils/helper.go", "package utils\nfunc Help(){}\n")
	writeFile(t, dir, "pkg/service/user.go", "package service\nfunc Get_user(){}\n")

	idx := NewPackageIndex()
	err := idx.ScanRepo(dir)
	require.NoError(t, err)

	// 验证 module 路径
	assert.Equal(t, "example.com/myapp", idx.ModulePath())

	// 验证包名→目录映射
	dirs := idx.PackageToDirs("auth")
	assert.Contains(t, dirs, "internal/auth")

	dirs = idx.PackageToDirs("utils")
	assert.Contains(t, dirs, "internal/utils")

	dirs = idx.PackageToDirs("service")
	assert.Contains(t, dirs, "pkg/service")

	// 反向查询
	pkg, ok := idx.DirToPackage("internal/auth")
	assert.True(t, ok)
	assert.Equal(t, "auth", pkg)
}

// TestPackageIndex_ResolveGoImport 验证 Go import 路径解析。
func TestPackageIndex_ResolveGoImport(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "go.mod", "module example.com/myapp\ngo 1.21\n")
	writeFile(t, dir, "internal/auth/handler.go", "package auth\nfunc Handle(){}\n")
	writeFile(t, dir, "pkg/service/user.go", "package service\nfunc Get(){}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// Module 路径 + 后缀
	d, ok := idx.Resolve(".", "example.com/myapp/internal/auth")
	assert.True(t, ok)
	assert.Equal(t, "internal/auth", d)

	// 不存在的路径
	_, ok = idx.Resolve(".", "example.com/myapp/unknown/pkg")
	assert.False(t, ok)
}

// TestPackageIndex_JavaProject 验证 Java 包名索引。
func TestPackageIndex_JavaProject(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "src/main/java/com/example/Main.java",
		"package com.example;\npublic class Main{}\n")
	writeFile(t, dir, "src/main/java/com/example/service/UserService.java",
		"package com.example.service;\npublic class UserService{}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// Java 包名使用点号分隔
	dirs := idx.PackageToDirs("com.example")
	assert.Contains(t, dirs, "src/main/java/com/example")

	dirs = idx.PackageToDirs("com.example.service")
	assert.Contains(t, dirs, "src/main/java/com/example/service")
}

// TestPackageIndex_PythonProject 验证 Python 包名索引。
func TestPackageIndex_PythonProject(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "src/__init__.py", "")
	writeFile(t, dir, "src/utils/__init__.py", "")
	writeFile(t, dir, "src/utils/helper.py", "def help(): pass\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("src.utils")
	assert.Contains(t, dirs, "src/utils")
}

// TestPackageIndex_RelativeImport 验证相对路径解析。
func TestPackageIndex_RelativeImport(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "pkg/a/main.go", "package main\nfunc main(){}\n")
	writeFile(t, dir, "pkg/b/util.go", "package b\nfunc Util(){}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// 相对路径（./pkg/b → pkg/b）
	d, ok := idx.Resolve("pkg/a", "../b")
	assert.True(t, ok)
	assert.Equal(t, "pkg/b", d)
}

// writeFile 是测试辅助函数。
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
}
