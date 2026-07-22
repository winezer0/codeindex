package pkgindex

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPackageIndexKotlinProject verifies Kotlin package declaration indexing.
func TestPackageIndexKotlinProject(t *testing.T) {
	dir := t.TempDir()

	writeLangFile(t, dir, "src/main/kotlin/com/example/App.kt",
		"package com.example\n\nclass App\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("com.example")
	assert.Contains(t, dirs, "src/main/kotlin/com/example")

	resolved, ok := idx.Resolve(".", "com.example")
	assert.True(t, ok)
	assert.Equal(t, "src/main/kotlin/com/example", resolved)
}

// TestPackageIndexPHPProject verifies PHP namespace declaration indexing.
func TestPackageIndexPHPProject(t *testing.T) {
	dir := t.TempDir()

	writeLangFile(t, dir, "src/Foo/Bar/User.php",
		"<?php\nnamespace Foo\\Bar;\nclass User {}\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("Foo.Bar")
	assert.Contains(t, dirs, "src/Foo/Bar")

	resolved, ok := idx.Resolve(".", "Foo\\Bar")
	assert.True(t, ok)
	assert.Equal(t, "src/Foo/Bar", resolved)
}

// TestPackageIndexRustProject verifies Rust crate module path indexing.
func TestPackageIndexRustProject(t *testing.T) {
	dir := t.TempDir()

	writeLangFile(t, dir, "src/lib.rs", "pub mod common;\n")
	writeLangFile(t, dir, "src/common/vuln_child.rs", "pub struct VulnChild;\n")
	writeLangFile(t, dir, "src/cmd_exec/interface_impl.rs", "pub struct InterfaceImpl;\n")

	idx := NewPackageIndex()
	require.NoError(t, idx.ScanRepo(dir))

	dirs := idx.PackageToDirs("common.vuln_child")
	assert.Contains(t, dirs, "src/common")

	resolved, ok := idx.Resolve(".", "crate::common::vuln_child")
	assert.True(t, ok)
	assert.Equal(t, "src/common", resolved)

	resolved, ok = idx.Resolve(".", "crate::cmd_exec::interface_impl")
	assert.True(t, ok)
	assert.Equal(t, "src/cmd_exec", resolved)
}

// writeLangFile writes a test source file.
func writeLangFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0644))
}
