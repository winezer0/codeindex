package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsemitter"
)

func TestValidateParserPrecontextRequiresProductionIdentity(t *testing.T) {
	tests := []struct {
		name    string
		context *precontext.Context
		wantErr string
	}{
		{name: "nil", wantErr: "parser precontext is nil"},
		{name: "missing root", context: &precontext.Context{Repo: precontext.RepoContext{RepoPrefix: "repo", WorkspaceID: "workspace"}}, wantErr: "parser precontext repository root is empty"},
		{name: "missing repo", context: &precontext.Context{Repo: precontext.RepoContext{RootPath: ".", WorkspaceID: "workspace"}}, wantErr: "parser precontext repo prefix is empty"},
		{name: "missing workspace", context: &precontext.Context{Repo: precontext.RepoContext{RootPath: ".", RepoPrefix: "repo"}}, wantErr: "parser precontext workspace ID is empty"},
		{name: "valid without project", context: &precontext.Context{Repo: precontext.RepoContext{RootPath: ".", RepoPrefix: "repo", WorkspaceID: "workspace"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateParserPrecontext(tt.context)
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.wantErr)
		})
	}
}
func TestBuildParserContextUsesPhase0ModuleHints(t *testing.T) {
	root := t.TempDir()
	writeParserContextTestFile(t, root, "go.mod", "module example.com/app\n\nrequire github.com/acme/lib v1.2.3\n")
	writeParserContextTestFile(t, root, "package.json", `{"dependencies":{"lodash":"^4.17.21","shared":"npm:@acme/shared-lib@1.4.0"}}`)
	writeParserContextTestFile(t, root, "tsconfig.json", `{"compilerOptions":{"baseUrl":".","paths":{"@app/*":["src/app/*"]}}}`)
	writeParserContextTestFile(t, root, "internal/service/service.go", "package service\n")
	writeParserContextTestFile(t, root, "src/app/util.ts", "export const x = 1\n")
	idx := &Indexer{
		graph:       graph_memory.New(),
		repoPrefix:  "repo-a",
		workspaceID: "ws-1",
		rootPath:    root,
	}
	idx.Phase0PreScan(root)
	pc, err := idx.buildParserContext("src/app/util.ts", basetypes.LanguageTypeScript)
	require.NoError(t, err)
	require.Equal(t, "repo-a|.", pc.Workspace.RepoPrefix)
	require.Equal(t, "ws-1", pc.Workspace.WorkspaceID)
	require.Empty(t, pc.Module.ModuleName)
	require.Equal(t, "^4.17.21", pc.Module.Dependencies["lodash"])
	require.Equal(t, "npm:@acme/shared-lib@1.4.0", pc.Module.Dependencies["shared"])
	require.Equal(t, "npm:@acme/shared-lib@1.4.0", pc.Module.Dependencies["@acme/shared-lib"])
	require.True(t, pc.Module.WorkspacePkgs["example.com/app/internal/service"])
	require.True(t, pc.Module.WorkspacePkgs["src/app"])
	require.Equal(t, "src/app", pc.Module.PathAliases["@app"])
	em := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Context: pc})
	path, moduleClass := em.ApplyImportContext("@app/util", basetypes.ModuleUnknown)
	require.Equal(t, "src/app/util", path)
	require.Equal(t, basetypes.ModuleLocalProject, moduleClass)
	require.Equal(t, basetypes.ModuleUnknown, pc.ClassifyImportModule("github.com/acme/lib/pkg"))
}
func TestBuildParserContextUsesMinimalPrecontext(t *testing.T) {
	root := t.TempDir()
	writeParserContextTestFile(t, root, "go.mod", "module example.com/app\n\nrequire github.com/acme/lib v1.2.3\n")
	writeParserContextTestFile(t, root, "pkg/foo/foo.go", "package foo\n")
	idx := &Indexer{
		repoPrefix:  "repo-a",
		workspaceID: "ws-1",
		rootPath:    root,
	}
	idx.prectx = &precontext.Context{Repo: precontext.RepoContext{
		RootPath:    root,
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-1",
	}}
	pc, err := idx.buildParserContext("pkg/foo/foo.go", basetypes.LanguageGo)
	require.NoError(t, err)
	require.Equal(t, "repo-a", pc.Workspace.RepoPrefix)
	require.Equal(t, "ws-1", pc.Workspace.WorkspaceID)
	require.Empty(t, pc.Module.Dependencies)
	require.Empty(t, pc.Module.WorkspacePkgs)
}

func TestBuildParserContextCarriesDetectedRuntime(t *testing.T) {
	root := t.TempDir()
	writeParserContextTestFile(t, root, "package.json", `{"name":"web","browser":"dist/app.js"}`)
	writeParserContextTestFile(t, root, "src/app.ts", "fetch('/api')\n")
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace", rootPath: root}
	idx.Phase0PreScan(root)
	pc, err := idx.buildParserContext("src/app.ts", basetypes.LanguageTypeScript)
	require.NoError(t, err)
	require.Equal(t, basetypes.RuntimeBrowser, pc.Module.RuntimeEnvironment)
}

func TestBuildParserContextExplicitRuntimeOverridesDetection(t *testing.T) {
	root := t.TempDir()
	writeParserContextTestFile(t, root, "package.json", `{"name":"web","browser":"dist/app.js"}`)
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace", rootPath: root, config: IndexConfig{RuntimeEnvironment: basetypes.RuntimeNode}}
	idx.Phase0PreScan(root)
	pc, err := idx.buildParserContext("src/app.ts", basetypes.LanguageTypeScript)
	require.NoError(t, err)
	require.Equal(t, basetypes.RuntimeNode, pc.Module.RuntimeEnvironment)
}

func TestNewRejectsInvalidRuntimeEnvironment(t *testing.T) {
	_, err := New(graph_memory.New(), nil, IndexConfig{RuntimeEnvironment: "invalid"}, nil)
	require.EqualError(t, err, `invalid runtime environment "invalid"`)
}
func writeParserContextTestFile(t *testing.T, root, relPath, content string) {
	t.Helper()
	fullPath := filepath.Join(root, filepath.FromSlash(relPath))
	require.NoError(t, os.MkdirAll(filepath.Dir(fullPath), 0o755))
	require.NoError(t, os.WriteFile(fullPath, []byte(content), 0o644))
}
