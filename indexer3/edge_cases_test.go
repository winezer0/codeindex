package indexer3_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/parser/basetypes"
)

// TestEdgeCases_EmptyGoMain 验证只有 package main 的空文件。
func TestEdgeCases_EmptyGoMain(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", "package main\n")

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	assert.Equal(t, 1, res.FileCount)
	// 至少应该有 KindFile 节点
	fileNodes := FindNodesByKind(g, basetypes.KindFile)
	assert.GreaterOrEqual(t, len(fileNodes), 1)
}

// TestEdgeCases_NoGoMod 验证无 go.mod 的 Go 项目。
func TestEdgeCases_NoGoMod(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("main.go", `package main

func main() {}
`)

	g, _, res := IndexFixture(t, fixture, DefaultConfig())

	// 无 go.mod 也能正常工作
	assert.Equal(t, 1, res.FileCount)
	AssertNodeExists(t, g, "main", basetypes.KindFunction)
}

// TestEdgeCases_SameNameFunctions 验证同名函数跨文件。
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

	// 同名函数应该分别存在于各自的包中
	processNodes := FindNodesByName(g, "Process")
	assert.GreaterOrEqual(t, len(processNodes), 2, "should have Process in both packages")
}

// TestEdgeCases_NestedPackages 验证深层嵌套包。
func TestEdgeCases_NestedPackages(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddGoFiles(map[string]string{
			"a/b/c/d/deep.go": `package deep

func DeepFunc() {}
`,
		})

	g, idx, _ := IndexFixture(t, fixture, DefaultConfig())

	// 包名索引应该能解析深层路径
	dirs, ok := idx.PackageIndex().Resolve(".", "example.com/test/a/b/c/d")
	assert.True(t, ok, "should resolve deeply nested package")
	assert.Equal(t, "a/b/c/d", dirs)

	AssertNodeExists(t, g, "DeepFunc", basetypes.KindFunction)
}

// TestEdgeCases_ExcludedFiles 验证排除规则生效。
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

	// 排除的文件不应产生函数节点
	generatedNodes := FindNodesByName(g, "Handler")
	for _, n := range generatedNodes {
		if n.FilePath != "" {
			assert.NotContains(t, n.FilePath, "generated",
				"excluded files should not be indexed")
		}
	}
}

// TestEdgeCases_LargeFileCount 验证较多文件时的索引稳定性。
func TestEdgeCases_LargeFileCount(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxWorkers = 2

	fixture := NewRepoFixture().
		SetGoMod("example.com/test")

	// 创建 10 个文件，每个文件一个函数
	for i := 0; i < 10; i++ {
		name := "pkg" + string(rune('0'+i)) + "/file.go"
		content := "package pkg" + string(rune('0'+i)) + "\n\nfunc Func" +
			string(rune('0'+i)) + "() {}\n"
		fixture.AddFile(name, content)
	}

	g, _, res := IndexFixture(t, fixture, cfg)

	assert.Equal(t, 10, res.FileCount, "should index all 10 files")
	assert.GreaterOrEqual(t, len(g.AllNodes()), 20, "should have file + function nodes")

	// 所有边都应解析
	AssertAllEdgesResolved(t, g)
}

// TestEdgeCases_SpecialCharsInPath 验证特殊字符路径。
func TestEdgeCases_SpecialCharsInPath(t *testing.T) {
	fixture := NewRepoFixture().
		SetGoMod("example.com/test").
		AddFile("my-pkg/handler.go", `package mypkg

func Handler() {}
`)

	g, _, _ := IndexFixture(t, fixture, DefaultConfig())

	AssertNodeExists(t, g, "Handler", basetypes.KindFunction)
}
