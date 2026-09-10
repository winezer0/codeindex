package importlink

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveFileImportsKeepsMultiFileNamespaceAsModule verifies that multi-file namespaces do not arbitrarily link a single file.
func TestResolveFileImportsKeepsMultiFileNamespaceAsModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "pkg_a/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_a/common/file.go"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "pkg_b/common/file.go", Kind: basetypes.KindFile, FilePath: "pkg_b/common/file.go"})
	edge := &basetypes.Edge{
		From:              "caller.go",
		To:                basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "common", IsResolved: false}.ToNodeID(),
		Kind:              basetypes.EdgeImports,
		TargetModuleClass: basetypes.ModuleLocalProject,
	}
	store.AddEdgeContext(context.Background(), edge)
	fileResolved, err := ResolveFileImports(context.Background(), store)
	assert.NoError(t, err)
	moduleResolved, err := ResolveExternalImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Equal(t, 0, fileResolved)
	assert.Equal(t, 1, moduleResolved)
	assert.Equal(t, basetypes.KindModule, basetypes.ToNodeFromID(edge.To).NodeKind)
	assert.Equal(t, basetypes.ResolutionMissing, edge.ResolutionState)
	assert.Equal(t, basetypes.ResolutionMissing, graph_testutil.Node(t, context.Background(), store, edge.To).ResolutionState)
	assert.Equal(t, basetypes.OriginSpeculative, edge.Origin)
	assert.Equal(t, basetypes.ResolverReasonLocalMiss, edge.Meta[basetypes.MetaResolverReason])
}

// TestResolveFileImportsHandlesLanguageLocalPaths 验证语言专用本地路径解析，入参为测试上下文，返回值为空。
func TestResolveFileImportsHandlesLanguageLocalPaths(t *testing.T) {
	tests := []struct {
		name       string
		filePath   string
		sourceFile string
		importPath string
	}{
		{name: "php dir expression", filePath: "src/common.php", sourceFile: "src/main.php", importPath: "__DIR__ . '/common.php'"},
		{name: "rust crate path", filePath: "common/vuln_child.rs", sourceFile: "func_call.rs", importPath: "crate::common::vuln_child::VulnChild"},
		{name: "rust super path", filePath: "common/vuln_parent.rs", sourceFile: "common/vuln_child.rs", importPath: "super::vuln_parent::VulnParent"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := graph_memory.New()
			store.AddNodeContext(context.Background(), &basetypes.Node{ID: test.filePath, Kind: basetypes.KindFile, FilePath: test.filePath})
			edge := importEdge(test.sourceFile, test.importPath, basetypes.ModuleLocalProject)
			store.AddEdgeContext(context.Background(), edge)
			resolved, err := ResolveFileImports(context.Background(), store)
			assert.NoError(t, err)
			assert.Equal(t, 1, resolved)
			assert.Equal(t, test.filePath, edge.To)
			assert.Equal(t, basetypes.OriginASTResolved, edge.Origin)
		})
	}
}

// TestResolveFileImportsUsesStructuredImportPath 验证包符号导入优先使用结构化包路径，入参为测试上下文，返回值为空。
func TestResolveFileImportsUsesStructuredImportPath(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "alpha/Service.kt", Kind: basetypes.KindFile, FilePath: "alpha/Service.kt"})
	edge := importEdge("app/Main.kt", "alpha.execute", basetypes.ModuleLocalProject)
	edge.Meta = map[string]any{
		basetypes.MetaImportPath:   "alpha",
		basetypes.MetaImportedName: "execute",
	}
	store.AddEdgeContext(context.Background(), edge)
	resolved, err := ResolveFileImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Equal(t, 1, resolved)
	assert.Equal(t, "alpha/Service.kt", edge.To)
	assert.Equal(t, basetypes.OriginASTResolved, edge.Origin)
}

// TestResolveExternalImportsClassifiesFallback 验证本地未命中和真实外部依赖分类，入参为测试上下文，返回值为空。
func TestResolveExternalImportsClassifiesFallback(t *testing.T) {
	tests := []struct {
		name        string
		importPath  string
		module      basetypes.ModuleClass
		wantModule  basetypes.ModuleClass
		wantState   basetypes.ResolutionState
		wantReason  any
		wantMissing bool
	}{
		{name: "local miss", importPath: "./missing", module: basetypes.ModuleLocalProject, wantModule: basetypes.ModuleLocalProject, wantState: basetypes.ResolutionMissing, wantReason: basetypes.ResolverReasonLocalMiss, wantMissing: true},
		{name: "external dependency", importPath: "external-sdk", wantModule: basetypes.ModuleDependency, wantState: basetypes.ResolutionExternal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := graph_memory.New()
			edge := importEdge("src/main.ts", test.importPath, test.module)
			store.AddEdgeContext(context.Background(), edge)
			resolved, err := ResolveExternalImports(context.Background(), store)
			assert.NoError(t, err)
			assert.Equal(t, 1, resolved)
			assert.Equal(t, test.wantModule, edge.TargetModuleClass)
			assert.Equal(t, test.wantState, edge.ResolutionState)
			assert.Equal(t, test.wantReason, edge.Meta[basetypes.MetaResolverReason])
			if test.wantMissing {
				assert.Equal(t, basetypes.OriginSpeculative, edge.Origin)
			}
			node := graph_testutil.Node(t, context.Background(), store, edge.To)
			assert.Equal(t, test.wantModule, node.ModuleClass)
			assert.Equal(t, test.wantState, node.ResolutionState)
			assert.Equal(t, test.wantReason, node.Meta[basetypes.MetaResolverReason])
			assert.Equal(t, test.wantMissing, node.ResolutionState == basetypes.ResolutionMissing)
		})
	}
}

func TestResolveExternalImportsSkipsUntrackedImportEdges(t *testing.T) {
	store := graph_memory.New()
	edge := &basetypes.Edge{
		From: "caller", To: "", Kind: basetypes.EdgeImports,
		Origin: basetypes.OriginASTInferred,
	}
	store.AddEdgeContext(context.Background(), edge)
	resolved, err := ResolveExternalImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Zero(t, resolved)
	assert.Len(t, graph_testutil.OutEdges(t, context.Background(), store, "caller"), 1)
}

func importEdge(sourceFile, importPath string, module basetypes.ModuleClass) *basetypes.Edge {
	return &basetypes.Edge{
		From:               sourceFile,
		To:                 basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: importPath, Name: importPath}.ToNodeID(),
		Kind:               basetypes.EdgeImports,
		TargetModuleClass:  module,
		ResolutionState:    basetypes.ResolutionUnresolved,
		ResolutionEvidence: basetypes.EvidenceExplicitImport,
		SourceFile:         sourceFile,
	}
}

// TestResolveFileImportsPrefersLocalHeaderBeforeExternal verifies that local headers take precedence over external materialization.
func TestResolveFileImportsPrefersLocalHeaderBeforeExternal(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{
		ID:       "include/foo.h",
		Kind:     basetypes.KindFile,
		FilePath: "include/foo.h",
		Language: "c",
	})
	edge := &basetypes.Edge{
		From:               "src/main.c::main",
		To:                 basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "include/foo", Language: "c", IsResolved: false}.ToNodeID(),
		Kind:               basetypes.EdgeImports,
		ResolutionState:    basetypes.ResolutionUnresolved,
		ResolutionEvidence: basetypes.EvidenceExplicitImport,
		SourceFile:         "src/main.c",
	}
	store.AddEdgeContext(context.Background(), edge)
	fileResolved, err := ResolveFileImports(context.Background(), store)
	assert.NoError(t, err)
	externalResolved, err := ResolveExternalImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Equal(t, 1, fileResolved)
	assert.Equal(t, 0, externalResolved)
	assert.Equal(t, "include/foo.h", edge.To)
	assert.Equal(t, basetypes.OriginASTResolved, edge.Origin)
	assert.NotEqual(t, basetypes.ModuleDependency, edge.TargetModuleClass)
}

// TestResolveFileImportsResolvesBareHeaderRelativeToSource verifies that local headers without directory prefix are resolved relative to the source file directory.
func TestResolveFileImportsResolvesBareHeaderRelativeToSource(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "src/handler.h", Kind: basetypes.KindFile, FilePath: "src/handler.h"})
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "other/handler.h", Kind: basetypes.KindFile, FilePath: "other/handler.h"})
	edge := &basetypes.Edge{
		From:              "src/handler.cpp",
		To:                basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "handler.h", Name: "handler.h", IsResolved: false}.ToNodeID(),
		Kind:              basetypes.EdgeImports,
		TargetModuleClass: basetypes.ModuleLocalProject,
		SourceFile:        "src/handler.cpp",
	}
	store.AddEdgeContext(context.Background(), edge)
	resolved, err := ResolveFileImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Equal(t, 1, resolved)
	assert.Equal(t, "src/handler.h", edge.To)
	assert.NotContains(t, edge.Meta, basetypes.MetaResolverReason)
}

// TestResolveFileImportsResolvesRootRelativeModule verifies that dot-relative imports from root directory files can link to target files.
func TestResolveFileImportsResolvesRootRelativeModule(t *testing.T) {
	store := graph_memory.New()
	store.AddNodeContext(context.Background(), &basetypes.Node{ID: "service.ts", Kind: basetypes.KindFile, FilePath: "service.ts"})
	edge := &basetypes.Edge{
		From:              "main.ts",
		To:                basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "./service", Name: "execute", IsResolved: false}.ToNodeID(),
		Kind:              basetypes.EdgeImports,
		TargetModuleClass: basetypes.ModuleLocalProject,
		SourceFile:        "main.ts",
	}
	store.AddEdgeContext(context.Background(), edge)
	resolved, err := ResolveFileImports(context.Background(), store)
	assert.NoError(t, err)
	assert.Equal(t, 1, resolved)
	assert.Equal(t, "service.ts", edge.To)
}
