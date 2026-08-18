package indexer_test

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

// TestEdgeCases_EmptyGoMain verifies an empty file with only package main.
func TestEdgeCases_EmptyGoMain(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", "package main\n")

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	assert.Equal(t, 1, res.FileCount)
	// Should have at least a KindFile node
	fileNodes := FindNodesByKind(g, basetypes.KindFile)
	assert.GreaterOrEqual(t, len(fileNodes), 1)
}

// TestEdgeCases_NoGoMod verifies a Go project without go.mod.
func TestEdgeCases_NoGoMod(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", `package main

func main() {}
`)

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	// Works fine without go.mod
	assert.Equal(t, 1, res.FileCount)
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}

// TestEdgeCases_SameNameFunctions verifies same-named functions across files.
func TestEdgeCases_SameNameFunctions(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"a/user.go": `package a

func Process() {}
`,
			"b/user.go": `package b

func Process() {}
`,
		})

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	// Same-named functions should exist in their respective packages
	processNodes := FindNodesByName(g, "Process")
	assert.GreaterOrEqual(t, len(processNodes), 2, "should have Process in both packages")
}

// TestEdgeCases_NestedPackages verifies deeply nested packages.
func TestEdgeCases_NestedPackages(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"a/b/c/d/deep.go": `package deep

func DeepFunc() {}
`,
		})

	g, idx, _ := IndexFixture(t, fixture, DefaultConfig())

	// Package name index should resolve deep paths
	dirs, ok := idx.PackageIndex().Resolve(".", "example.com/test/a/b/c/d")
	assert.True(t, ok, "should resolve deeply nested package")
	assert.Equal(t, "a/b/c/d", dirs)

	AssertNodeExists(t, g, "DeepFunc", basetypes.KindFunction)
}

// TestEdgeCases_ExcludedFiles verifies that exclusion rules take effect.
func TestEdgeCases_ExcludedFiles(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ExcludePatterns = []string{"**/generated/**"}

	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"main.go":              `package main; func main() {}`,
			"generated/handler.go": `package generated; func Handler() {}`,
		})

	g, _, _ := IndexFixture(t, fixture, cfg)

	// Excluded files should not produce function nodes
	generatedNodes := FindNodesByName(g, "Handler")
	for _, n := range generatedNodes {
		if n.FilePath != "" {
			assert.NotContains(t, n.FilePath, "generated",
				"excluded files should not be indexed")
		}
	}
}

// TestEdgeCases_LargeFileCount verifies indexing stability with many files.
func TestEdgeCases_LargeFileCount(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxWorkers = 2

	fixture := NewRepoFixture().
		SetGoMod("example.com/test")

	// Create 10 files, each with one function
	for i := 0; i < 10; i++ {
		name := "pkg" + string(rune('0'+i)) + "/file.go"
		content := "package pkg" + string(rune('0'+i)) + "\n\nfunc Func" +
			string(rune('0'+i)) + "() {}\n"
		fixture.AddFile(name, content)
	}

	g, _, res := IndexFixture(t, fixture, cfg)

	assert.Equal(t, 10, res.FileCount, "should index all 10 files")
	assert.GreaterOrEqual(t, len(graph_testutil.AllNodes(t, context.Background(), g)), 20, "should have file + function nodes")

	// All edges should be resolved
	AssertAllEdgesResolved(t, g)
}

// TestEdgeCases_SpecialCharsInPath verifies paths with special characters.
func TestEdgeCases_SpecialCharsInPath(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddFile("my-pkg/handler.go", `package mypkg

func Handler() {}
`)

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	AssertNodeExists(t, g, "Handler", basetypes.KindFunction)
}
