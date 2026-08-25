package pkgindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/excludes"
)

type cancelAfterChecksContext struct {
	context.Context
	remaining int32
}

func (c *cancelAfterChecksContext) Err() error {
	if atomic.AddInt32(&c.remaining, -1) <= 0 {
		return context.Canceled
	}
	return nil
}

func TestPackageIndexContextCancellationStopsTraversal(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/cancel\n")
	for i := 0; i < 20; i++ {
		writeFile(t, dir, filepath.Join("pkg", fmt.Sprintf("file%d.go", i)), "package pkg\n")
	}
	spec := excludes.DefaultPolicySpec()
	policy, err := spec.Build(dir, nil)
	require.NoError(t, err)
	scanCtx := &cancelAfterChecksContext{Context: context.Background(), remaining: 4}

	err = NewPackageIndex().ScanRepoWithPolicyContext(scanCtx, dir, policy)

	require.ErrorIs(t, err, context.Canceled)
}

// TestPackageIndex_GoProject verifies package name indexing for Go projects.
func TestPackageIndex_GoProject(t *testing.T) {
	dir := t.TempDir()

	// Create go.mod
	writeFile(t, dir, "go.mod", "module example.com/myapp\ngo 1.21\n")

	// Create Go files
	writeFile(t, dir, "main.go", "package main\nfunc main(){}\n")
	writeFile(t, dir, "internal/auth/handler.go", "package auth\nfunc Handle(){}\n")
	writeFile(t, dir, "internal/utils/helper.go", "package utils\nfunc Help(){}\n")
	writeFile(t, dir, "pkg/service/user.go", "package service\nfunc Get_user(){}\n")

	idx := NewPackageIndex()
	err := idx.ScanRepo(dir)
	require.NoError(t, err)

	// Verify module path
	assert.Equal(t, "example.com/myapp", idx.ModulePath())

	// Verify package name → directory mapping
	dirs := idx.PackageToDirs("auth")
	assert.Contains(t, dirs, "internal/auth")

	dirs = idx.PackageToDirs("utils")
	assert.Contains(t, dirs, "internal/utils")

	dirs = idx.PackageToDirs("service")
	assert.Contains(t, dirs, "pkg/service")

	// Reverse lookup
	pkg, ok := idx.DirToPackage("internal/auth")
	assert.True(t, ok)
	assert.Equal(t, "auth", pkg)
}

func TestPackageIndexRespectsGitignore(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, ".gitignore", "ignored.go\nignored/\n")
	writeFile(t, dir, "keep/keep.go", "package keep\n")
	writeFile(t, dir, "ignored.go", "package ignored\n")
	writeFile(t, dir, "ignored/cache.go", "package cache\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))
	assert.Contains(t, idx.PackageToDirs("keep"), "keep")
	assert.Empty(t, idx.PackageToDirs("ignored"))
	assert.Empty(t, idx.PackageToDirs("cache"))
}

func TestPackageIndexWithPolicyRespectsCustomPatterns(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "generated/output.go", "package generated\n")
	writeFile(t, dir, "src/main.go", "package main\n")

	policy, err := excludes.NewPolicy(excludes.PolicyOptions{
		Root:             dir,
		Patterns:         []string{"generated/"},
		UseBuiltinDirs:   true,
		UseBuiltinFiles:  true,
		RespectGitignore: true,
	})
	require.NoError(t, err)

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepoWithPolicy(dir, policy))
	assert.Empty(t, idx.PackageToDirs("generated"))
	assert.Contains(t, idx.PackageToDirs("main"), "src")
}

func TestPackageIndexWithNilPolicyReturnsError(t *testing.T) {
	idx := NewPackageIndex()
	require.ErrorContains(t, idx.ScanRepoWithPolicy(t.TempDir(), nil), "exclusion policy is nil")
}

func TestPackageIndexBoundsDeclarationScan(t *testing.T) {
	dir := t.TempDir()
	content := strings.Repeat("// filler\n", maxPackageScanBytes/len("// filler\n")) + "package late\n"
	writeFile(t, dir, "late.go", content)

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))
	assert.Empty(t, idx.PackageToDirs("late"))
}

// TestPackageIndex_ResolveGoImport verifies Go import path resolution.
func TestPackageIndex_ResolveGoImport(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "go.mod", "module example.com/myapp\ngo 1.21\n")
	writeFile(t, dir, "internal/auth/handler.go", "package auth\nfunc Handle(){}\n")
	writeFile(t, dir, "pkg/service/user.go", "package service\nfunc Get(){}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// Module path + suffix
	d, ok := idx.Resolve(".", "example.com/myapp/internal/auth")
	assert.True(t, ok)
	assert.Equal(t, "internal/auth", d)

	// Non-existent path
	_, ok = idx.Resolve(".", "example.com/myapp/unknown/pkg")
	assert.False(t, ok)
}

// TestPackageIndex_JavaProject verifies Java package name indexing.
func TestPackageIndex_JavaProject(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "src/main/java/com/example/Main.java",
		"package com.example;\npublic class Main{}\n")
	writeFile(t, dir, "src/main/java/com/example/service/UserService.java",
		"package com.example.service;\npublic class UserService{}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// Java package names use dot separators
	dirs := idx.PackageToDirs("com.example")
	assert.Contains(t, dirs, "src/main/java/com/example")

	dirs = idx.PackageToDirs("com.example.service")
	assert.Contains(t, dirs, "src/main/java/com/example/service")
}

// TestPackageIndex_PythonProject verifies Python package name indexing.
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

// TestPackageIndex_RelativeImport verifies relative path resolution.
func TestPackageIndex_RelativeImport(t *testing.T) {
	dir := t.TempDir()

	writeFile(t, dir, "pkg/a/main.go", "package main\nfunc main(){}\n")
	writeFile(t, dir, "pkg/b/util.go", "package b\nfunc Util(){}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	// Relative path (./pkg/b → pkg/b)
	d, ok := idx.Resolve("pkg/a", "../b")
	assert.True(t, ok)
	assert.Equal(t, "pkg/b", d)
}

// writeFile is a test helper function.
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
