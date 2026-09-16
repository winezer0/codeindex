package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer/internal/graphboundary"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/separser/resultfilter"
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
	idx := &Indexer{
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
	idx.Phase0PreScan(root)
	pc, err := idx.buildParserContext("main.go", "go")
	require.NoError(t, err)
	result, err := idx.extractFile("main.go", "go", src, pc)
	require.NoError(t, err)
	if result.Tree != nil {
		defer result.Tree.Release()
	}
	require.NoError(t, graphboundary.ValidateBeforeAddBatch(result, pc))
	resultfilter.Apply("main.go", resultfilter.Config{
		EnableFuncShape:   idx.config.EnableFuncShape,
		EnableTypeShape:   idx.config.EnableTypeShape,
		EnableConstants:   idx.config.EnableConstants,
		EnableConcurrency: idx.config.EnableConcurrency,
		EnablePubSub:      idx.config.EnablePubSub,
	}, result)
	_, _, err = identity.ApplyIdentityScope(context.Background(), identity.ApplyOptions{RepoPrefix: idx.repoPrefix, WorkspaceID: idx.workspaceID, ProjectID: idx.projectIDForRelPath("main.go"), ScopeID: testScopeID(t, idx, "main.go"), RepositoryRoot: root, ProjectRoot: idx.projectRootForID(idx.projectIDForRelPath("main.go")), BuildIdentityProvider: idx.config.BuildIdentityProvider, FriendProjects: idx.config.FriendProjects}, result)
	require.NoError(t, err)
	require.NoError(t, graphboundary.ValidateBeforeAddBatch(result, pc))
}
func TestParseSingleFileChecksScopeBeforeAddBatch(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n\ngo 1.21\n"), 0o644))
	src := []byte("package main\n\nfunc Hello() {}\n")
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), src, 0o644))
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	idx := &Indexer{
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
	idx.Phase0PreScan(root)
	res := &IndexResult{}
	idx.parseSingleFile(context.Background(), root, "main.go", res)
	require.Empty(t, res.FailedFiles)
	require.Greater(t, res.NodeCount, 0)
	require.Greater(t, res.EdgeCount, 0)
}
func TestParseSingleFileRejectsMissingParserPrecontext(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n\nfunc Hello() {}\n"), 0o644))
	reg := tsmgr.NewRegistry()
	reg.RegisterAll()
	idx := &Indexer{registry: reg, rootPath: root}
	res := &IndexResult{}
	require.NotPanics(t, func() {
		idx.parseSingleFile(context.Background(), root, "main.go", res)
	})
	require.Equal(t, []string{"main.go"}, res.FailedFiles)
	require.Len(t, res.Errors, 1)
	require.Contains(t, res.Errors[0].Error, "parser precontext is nil")
}
func TestValidateScopedBeforeAddBatchRejectsUnscopedCanonicalNodeID(t *testing.T) {
	pc := &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
		ScopeID:     "scope-test",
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
	err := graphboundary.ValidateBeforeAddBatch(&basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}}, pc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "scope_id")
}
func TestValidateScopedBeforeAddBatchRejectsUnpreparedNode(t *testing.T) {
	pc := testScopeParserContext()
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{{
		ID:        "raw-node-id",
		Kind:      basetypes.KindFunction,
		Name:      "Run",
		FilePath:  "main.go",
		StartLine: 1,
	}}}
	err := graphboundary.ValidateBeforeAddBatch(result, pc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "scope_id")
}
func TestValidateScopedBeforeAddBatchRejectsUnpreparedEdgeMeta(t *testing.T) {
	pc := testScopeParserContext()
	node := preparedScopeNode(pc)
	edge := &basetypes.Edge{
		From:       node.ID,
		To:         basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Call", IsResolved: false}.ToNodeID(),
		Kind:       basetypes.EdgeCalls,
		SourceFile: "main.go",
		Line:       1,
		Origin:     basetypes.OriginASTInferred,
	}
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{edge},
	}
	err := graphboundary.ValidateBeforeAddBatch(result, pc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "scope_id")
}
func TestValidateScopedBeforeAddBatchRejectsUnpreparedEdgeTarget(t *testing.T) {
	pc := testScopeParserContext()
	node := preparedScopeNode(pc)
	edge := &basetypes.Edge{
		From:       node.ID,
		To:         basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Call", IsResolved: false}.ToNodeID(),
		Kind:       basetypes.EdgeCalls,
		SourceFile: "main.go",
		Line:       1,
		Origin:     basetypes.OriginASTInferred,
	}
	edge.Meta = map[string]any{
		basetypes.MetaRepoPrefix:  "repo-a",
		basetypes.MetaWorkspaceID: "ws-1",
		basetypes.MetaProjectID:   "proj-1",
	}
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{edge},
	}
	err := graphboundary.ValidateBeforeAddBatch(result, pc)
	require.Error(t, err)
	require.Contains(t, err.Error(), "scope_id")
}
func testScopeParserContext() *basetypes.ParserContext {
	return &basetypes.ParserContext{Workspace: &basetypes.WorkspaceContext{
		RepoPrefix:  "repo-a",
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
		ScopeID:     "scope-test",
	}}
}
func preparedScopeNode(pc *basetypes.ParserContext) *basetypes.Node {
	node := &basetypes.Node{
		Kind:      basetypes.KindFunction,
		Name:      "Run",
		FilePath:  "main.go",
		StartLine: 1,
	}
	node.ID = basetypes.ToNodeIDWithContext(basetypes.ToNode{
		NodeKind:   node.Kind,
		Name:       node.Name,
		FilePath:   node.FilePath,
		StartLine:  node.StartLine,
		IsResolved: true,
	}, pc)
	basetypes.ApplyParserContextToNode(node, pc)
	return node
}
