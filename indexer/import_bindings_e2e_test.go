package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestStandardLibraryReceiverCallUsesCatalogDeclaration checks external declarations in the public call query.
func TestStandardLibraryReceiverCallUsesCatalogDeclaration(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, target string
		line                       int
	}{
		{
			name: "Go context", file: "service.go", target: "context.Context.Err", line: 4,
			source: "package service\nimport \"context\"\nfunc inspect(ctx context.Context) error {\n return ctx.Err()\n}\n",
		},
		{
			name: "Java list", file: "Service.java", target: "java.util.List.size", line: 4,
			source: "import java.util.List;\nclass Service {\n int inspect(List<String> items) {\n  return items.size();\n }\n}\n",
		},
		{
			name: "Java string parameter", file: "Service.java", target: "java.lang.String.isEmpty", line: 4,
			source: "class Service {\n boolean inspect(final String str) {\n  if (str == null) return true;\n  return str.isEmpty();\n }\n}\n",
		},
		{
			name: "Java string length", file: "Service.java", target: "java.lang.String.length", line: 3,
			source: "class Service {\n int inspect(String value) {\n  return value.length();\n }\n}\n",
		},
		{
			name: "Java string charAt", file: "Service.java", target: "java.lang.String.charAt", line: 3,
			source: "class Service {\n char inspect(String value) {\n  return value.charAt(0);\n }\n}\n",
		},
		{
			name: "Java substring start", file: "Service.java", target: "java.lang.String.substring", line: 3,
			source: "class Service {\n String inspect(String value) {\n  return value.substring(1);\n }\n}\n",
		},
		{
			name: "Java substring range", file: "Service.java", target: "java.lang.String.substring", line: 3,
			source: "class Service {\n String inspect(String value) {\n  return value.substring(1, 2);\n }\n}\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = false
			cfg.EnableStdlibCallableFallback = false
			fixture := NewRepoFixture().SetGoMod("example.test/status").AddFile(tc.file, tc.source)
			graph, _, _ := IndexFixture(t, fixture, cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{
				QueryType: "find_callees", Symbol: "inspect", Depth: 1,
			})
			require.NoError(t, err)
			require.Len(t, result.Nodes, 1, "boundaries: %+v", result.Boundaries)
			require.Len(t, result.Edges, 1)
			require.Empty(t, result.Boundaries)
			target, edge := result.Nodes[0], result.Edges[0]
			require.Equal(t, tc.target, target.QualName)
			require.Equal(t, basetypes.KindMethod, target.Kind)
			require.Equal(t, basetypes.ModuleStandardLibrary, target.ModuleClass)
			require.Equal(t, basetypes.ResolutionExternal, target.ResolutionState)
			require.Empty(t, target.FilePath)
			declaration := graph_testutil.Node(t, t.Context(), graph, target.ID)
			require.Equal(t, basetypes.DeclarationSynthetic, declaration.DeclarationOrigin)
			require.Empty(t, declaration.UnitID)
			require.Equal(t, target.ID, edge.To)
			require.Equal(t, tc.file, edge.SourceFile)
			require.Equal(t, tc.line, edge.Line)
		})
	}
}

// TestExternalCallPreservesUnindexedImportBoundary checks imports and caller queries without semantic providers.
func TestExternalCallPreservesUnindexedImportBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, local, importPath, call, receiver, receiverType string
		line, column                                                        int
		moduleClass                                                         basetypes.ModuleClass
	}{
		{
			name: "Go standard library receiver", file: "service.go",
			source: "package service\nimport \"context\"\nfunc inspect(ctx context.Context) <-chan struct{} {\n return ctx.Done()\n}\n",
			local:  "context", importPath: "context", call: "Done", receiver: "ctx", receiverType: "Context",
			line: 4, column: 9, moduleClass: basetypes.ModuleStandardLibrary,
		},
		{
			name: "TypeScript external receiver", file: "service.ts",
			source: "import type { Reader } from 'vendor-sdk';\nexport function inspect(client: Reader) {\n return client.lookup();\n}\n",
			local:  "Reader", importPath: "vendor-sdk", call: "lookup", receiver: "client", receiverType: "Reader",
			line: 3, column: 9, moduleClass: basetypes.ModuleDependency,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableGoAnalysis = false
			fixture := NewRepoFixture().SetGoMod("example.test/status").AddFile(tc.file, tc.source)
			graph, _, _ := IndexFixture(t, fixture, cfg)
			fileNodes := graph_testutil.FileNodes(t, t.Context(), graph, tc.file)
			require.NotEmpty(t, fileNodes)
			node := fileNodes[0]
			binding, found, err := graph.FindImportBindingInScopeContext(t.Context(), scope.CodeScope{
				WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
				ProjectID: node.ProjectID, ScopeID: node.ScopeID,
			}, tc.file, tc.local)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, tc.importPath, binding.ImportPath)
			require.Equal(t, tc.moduleClass, binding.ModuleClass)
			require.Empty(t, binding.TargetUnitID)
			require.Empty(t, binding.CandidateUnitIDs)
			require.Equal(t, basetypes.ResolutionExternal, binding.ResolutionState)

			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{
				QueryType: "find_callees", Symbol: "inspect", ScopeID: node.ScopeID, Depth: 1,
			})
			require.NoError(t, err)
			require.Empty(t, result.Nodes)
			require.Empty(t, result.Edges)
			require.Len(t, result.Boundaries, 1)
			boundary := result.Boundaries[0]
			require.Equal(t, tc.importPath, boundary.ImportPath)
			require.Equal(t, tc.call, boundary.CallName)
			require.Equal(t, tc.file, boundary.Edge.SourceFile)
			require.Equal(t, tc.line, boundary.Edge.Line)
			require.Equal(t, tc.column, boundary.Edge.SourceCol)
			require.Equal(t, basetypes.ResolutionStateUnresolvedName, boundary.Edge.ResolutionState)
			require.Empty(t, boundary.Candidates)
			require.Equal(t, tc.receiver, boundary.Edge.Meta[basetypes.MetaReceiver])
			require.Equal(t, tc.receiverType, boundary.Edge.Meta[basetypes.MetaReceiverType])
			require.Equal(t, basetypes.ResolverReasonUnresolvedTarget, boundary.Reason)
		})
	}
}

func TestGoStandardLibraryImportBindingKeepsExternalClassification(t *testing.T) {
	fixture := NewRepoFixture().SetGoMod("example.com/app").AddFile("main.go", "package main\n\nimport \"context\"\n\nfunc main() { _ = context.Background() }\n")
	graph, idx, _ := IndexSemanticFixture(t, fixture)
	fileNodes := graph_testutil.FileNodes(t, context.Background(), graph, "main.go")
	require.NotEmpty(t, fileNodes)
	nodeScope := fileNodes[0]
	reader := any(idx.Graph()).(graph_store.ScopedImportBindingReader)
	binding, found, err := reader.FindImportBindingInScopeContext(context.Background(), scope.CodeScope{
		WorkspaceID: nodeScope.WorkspaceID, RepoPrefix: nodeScope.RepoPrefix,
		ProjectID: nodeScope.ProjectID, ScopeID: nodeScope.ScopeID,
	}, "main.go", "context")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, basetypes.ImportBindingSourceGoPackages, binding.ResolutionSource)
	require.Equal(t, basetypes.ModuleStandardLibrary, binding.ModuleClass, "binding=%+v", binding)
	require.Equal(t, basetypes.ResolutionExternal, binding.ResolutionState)
}

func TestPHPStaticIncludeExpressionResolvesTargetUnit(t *testing.T) {
	fixture := NewRepoFixture().
		AddFile("FuncCall.php", "<?php\nrequire_once __DIR__ . '/cmd_exec/InterfaceImpl.php';\nrequire_once __DIR__ . '/common/VulnChild.php';\n").
		AddFile("cmd_exec/InterfaceImpl.php", "<?php\nclass InterfaceImpl {}\n").
		AddFile("common/VulnChild.php", "<?php\nclass VulnChild { public function value() { return ''; } }\n")
	graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
	fileNodes := graph_testutil.FileNodes(t, context.Background(), graph, "FuncCall.php")
	require.NotEmpty(t, fileNodes)
	reader := any(graph).(graph_store.ScopedImportBindingReader)
	bindings, err := reader.ListImportBindingsInScopeContext(context.Background(), scope.CodeScope{
		WorkspaceID: fileNodes[0].WorkspaceID, RepoPrefix: fileNodes[0].RepoPrefix,
		ProjectID: fileNodes[0].ProjectID, ScopeID: fileNodes[0].ScopeID,
	}, "FuncCall.php")
	require.NoError(t, err)
	require.Len(t, bindings, 2)
	for _, binding := range bindings {
		require.Contains(t, []string{"cmd_exec/InterfaceImpl.php", "common/VulnChild.php"}, binding.ImportPath)
		require.Equal(t, binding.ImportPath, binding.UnitHint.LogicalPath)
		require.Equal(t, basetypes.ModuleLocalProject, binding.ModuleClass)
		require.Equal(t, basetypes.ResolutionResolved, binding.ResolutionState, "binding=%+v", binding)
		require.NotEmpty(t, binding.TargetUnitID)
	}
}

func TestImportBindingsPersistAcrossGoPythonJavaScriptAndTypeScript(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-language import fixture in short mode")
	}
	tests := []struct {
		name   string
		file   string
		code   string
		config string
		local  string
		path   string
	}{
		{name: "go config override", file: "main.go", code: "package main\n\nimport \"github.com/winezer0/go-gitignore\"\n\nfunc main() { anyignore.Func() }\n", config: "imports:\n  - language: go\n    import_path: github.com/winezer0/go-gitignore\n    package_name: anyignore\n", local: "anyignore", path: "github.com/winezer0/go-gitignore"},
		{name: "python from import", file: "main.py", code: "from bs4 import BeautifulSoup\nBeautifulSoup()\n", local: "BeautifulSoup", path: "bs4"},
		{name: "javascript named import", file: "main.js", code: "import { execute } from 'sdk';\nexecute();\n", local: "execute", path: "sdk"},
		{name: "javascript named alias", file: "main.js", code: "import { execute as run } from 'sdk';\nrun();\n", local: "run", path: "sdk"},
		{name: "javascript default import", file: "main.js", code: "import client from 'sdk';\nclient.run();\n", local: "client", path: "sdk"},
		{name: "typescript named import", file: "main.ts", code: "import { execute } from 'sdk';\nexecute();\n", local: "execute", path: "sdk"},
		{name: "typescript default import", file: "main.ts", code: "import client from 'sdk';\nclient.run();\n", local: "client", path: "sdk"},
		{name: "typescript namespace", file: "main.ts", code: "import * as sdk from 'sdk';\nsdk.run();\n", local: "sdk", path: "sdk"},
		{name: "java import", file: "Main.java", code: "package demo;\nimport com.example.Foo;\nclass Main { Foo value; }\n", local: "Foo", path: "com/example/Foo"},
		{name: "php import", file: "main.php", code: "<?php\nuse App\\Service\\Foo;\nclass Main {}\n", local: "Foo", path: "App\\Service\\Foo"},
		{name: "rust import", file: "main.rs", code: "use serde::Deserialize;\nfn main() {}\n", local: "Deserialize", path: "serde"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := NewRepoFixture().AddFile(tt.file, tt.code)
			if tt.config != "" {
				fixture.AddFile(".codeindex.imports.yaml", tt.config)
			}
			graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
			fileNodes := graph_testutil.FileNodes(t, context.Background(), graph, tt.file)
			require.NotEmpty(t, fileNodes)
			nodeScope := fileNodes[0]
			reader := any(graph).(graph_store.ScopedImportBindingReader)
			binding, found, err := reader.FindImportBindingInScopeContext(context.Background(), scope.CodeScope{
				WorkspaceID: nodeScope.WorkspaceID, RepoPrefix: nodeScope.RepoPrefix,
				ProjectID: nodeScope.ProjectID, ScopeID: nodeScope.ScopeID,
			}, tt.file, tt.local)
			require.NoError(t, err)
			require.True(t, found)
			require.Equal(t, tt.path, binding.ImportPath)
		})
	}
}

// TestJavaStringReceiverBoundaries prevents catalog matching across receiver scopes.
func TestJavaStringReceiverBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, source, target string }{
		{"local String", "class String { boolean isEmpty() { return false; } }\nclass Service { boolean inspect(String value) { return value.isEmpty(); } }", ".String.isEmpty"},
		{"imported String", "import vendor.String;\nclass Service { boolean inspect(String value) { return value.isEmpty(); } }", ""},
		{"unknown receiver", "class Service { boolean inspect(Unknown value) { return value.isEmpty(); } }", ""},
		{"parameter shadows field", "class Service { String value; boolean inspect(Unknown value) { return value.isEmpty(); } }", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.EnableSemanticPhase = false
			cfg.EnableStdlibCallableFallback = false
			graph, _, _ := IndexFixture(t, NewRepoFixture().AddFile("Service.java", tc.source), cfg)
			service, err := queryserv.NewService(graph)
			require.NoError(t, err)
			result, err := service.GraphQuery(t.Context(), toolscontract.GraphQueryRequest{QueryType: "find_callees", Symbol: "inspect", Depth: 1})
			require.NoError(t, err)
			if tc.target == "" {
				require.Empty(t, result.Nodes)
				require.Len(t, result.Boundaries, 1)
				require.Equal(t, "isEmpty", result.Boundaries[0].CallName)
				return
			}
			require.Empty(t, result.Boundaries)
			require.Len(t, result.Nodes, 1)
			require.Equal(t, tc.target, result.Nodes[0].QualName, "node=%+v", result.Nodes[0])
			require.Equal(t, "Service.java", result.Nodes[0].FilePath)
		})
	}
}
