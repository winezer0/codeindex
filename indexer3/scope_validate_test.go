package indexer3

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

func TestPhase1ResultScopedBeforeAddBatch(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.21\n"), 0o644))
	src := []byte("package main\n\nfunc Hello() { println(\"x\") }\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), src, 0o644))

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	idx := &Indexer3{
		registry:    reg,
		repoPrefix:  "repo-a",
		workspaceID: "ws-1",
		rootPath:    root,
		config: IndexConfig{
			EnableFuncShape:   true,
			EnableTypeShape:   true,
			EnableConstants:   true,
			EnableConcurrency: true,
			EnablePubSub:      true,
		},
	}
	pc := idx.buildParserContext(root, "main.go", "go")
	result, err := idx.extractFile("main.go", "go", src, pc)
	require.NoError(t, err)
	if result.Tree != nil {
		defer result.Tree.Release()
	}

	require.NoError(t, validateScopedBeforeAddBatch(result, pc))
	idx.applyCoverageDomains("main.go", "go", src, result)
	idx.detectEntrypoints("main.go", "go", result)
	idx.applyIdentityScope(root, "main.go", result)
	require.NoError(t, validateScopedBeforeAddBatch(result, pc))
}

func TestParseSingleFileChecksScopeBeforeAddBatch(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.21\n"), 0o644))
	src := []byte("package main\n\nfunc Hello() {}\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), src, 0o644))

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	idx := &Indexer3{
		graph:       graph_memory.New(),
		registry:    reg,
		repoPrefix:  "repo-a",
		workspaceID: "ws-1",
		rootPath:    root,
		config: IndexConfig{
			EnableFuncShape:   true,
			EnableTypeShape:   true,
			EnableConstants:   true,
			EnableConcurrency: true,
			EnablePubSub:      true,
		},
	}

	called := false
	previous := beforeAddBatchScopeCheck
	beforeAddBatchScopeCheck = func(result *basetypes.ExtractionResult, pc *basetypes.ParserContext) error {
		called = true
		return validateScopedBeforeAddBatch(result, pc)
	}
	defer func() { beforeAddBatchScopeCheck = previous }()

	res := &IndexResult{}
	idx.parseSingleFile(root, "main.go", res)
	require.True(t, called)
	require.Empty(t, res.FailedFiles)
	require.Greater(t, res.NodeCount, 0)
	require.Greater(t, res.EdgeCount, 0)
}

func TestValidateScopedBeforeAddBatchRejectsUnscopedCanonicalNodeID(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
	}}
	node := &basetypes.Node{
		Kind:        basetypes.KindFunction,
		Name:        "Run",
		FilePath:    "main.go",
		StartLine:   1,
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
		Meta: map[string]any{
			basetypes.MetaRepoPrefix:  "repo-a",
			basetypes.MetaWorkspaceID: "ws-1",
			basetypes.MetaProjectID:   "proj-1",
		},
	}
	node.ID = basetypes.ToNode{NodeKind: node.Kind, Name: node.Name, FilePath: node.FilePath, StartLine: node.StartLine, IsResolved: true}.ToNodeID()

	err := validateScopedBeforeAddBatch(&basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}}, pc)

	require.Error(t, err)
	require.Contains(t, err.Error(), "to.repo_prefix")
}
