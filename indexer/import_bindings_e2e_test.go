package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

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
