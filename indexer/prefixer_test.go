package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestApplyIdentityScope_RewritesLocalIdentifiers(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "services", "order")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example/order\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "main.go"), []byte("package order\n"), 0o644))

	node := &basetypes.Node{
		Kind:      basetypes.KindFunction,
		Name:      "Run",
		FilePath:  "services/order/main.go",
		StartLine: 3,
		StartCol:  1,
		Language:  basetypes.LanguageGo,
	}
	oldID := node.InitID()
	unresolvedID := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Missing",
		IsResolved: false,
	}.ToNodeID()
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{
			{From: oldID, To: oldID, Kind: basetypes.EdgeCalls},
			{From: oldID, To: unresolvedID, Kind: basetypes.EdgeCalls},
		},
		ConstValues: []*basetypes.ConstValue{{NodeID: oldID, FilePath: node.FilePath, Value: "value"}},
	}
	idx := &Indexer{repoPrefix: "platform-repo", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)

	idx.applyIdentityScope(root, "services/order/main.go", result)

	parsedNode := basetypes.ParseUnifiedNodeID(node.ID)
	require.Equal(t, "workspace-a", parsedNode.WorkspaceID)
	require.Equal(t, "platform-repo", parsedNode.RepoPrefix)
	require.Equal(t, "services/order", parsedNode.ProjectID)
	require.NotEqual(t, oldID, node.ID)
	require.Equal(t, node.ID, result.Edges[0].From)
	require.Equal(t, node.ID, result.Edges[0].To)
	require.Equal(t, node.ID, result.ConstValues[0].NodeID)

	parsedUnresolved := basetypes.ParseUnifiedNodeID(result.Edges[1].To)
	require.False(t, parsedUnresolved.IsResolved)
	require.Equal(t, "workspace-a", parsedUnresolved.WorkspaceID)
	require.Equal(t, "platform-repo", parsedUnresolved.RepoPrefix)
	require.Equal(t, "services/order", parsedUnresolved.ProjectID)
}

func TestApplyIdentityScope_DoesNotRewriteExternalTarget(t *testing.T) {
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", FilePath: "main.go", StartLine: 1}
	oldID := node.InitID()
	externalID := basetypes.ToNode{NodeKind: basetypes.KindModule, Name: "lodash", PkgName: "lodash", Ecosys: basetypes.SourceDep, IsResolved: true}.ToNodeID()
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{node},
		Edges: []*basetypes.Edge{{From: oldID, To: externalID, Kind: basetypes.EdgeCalls, Source: basetypes.SourceDep}},
	}
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example/repo\n"), 0o644))
	idx := &Indexer{repoPrefix: "repo-a", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)

	idx.applyIdentityScope(root, "main.go", result)

	require.Equal(t, externalID, result.Edges[0].To)
}

func TestApplyIdentityScopeNormalizesMismatchedLocalScope(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, "services", "order")
	require.NoError(t, os.MkdirAll(projectDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "go.mod"), []byte("module example/order\n"), 0o644))

	node := &basetypes.Node{
		Kind:        basetypes.KindFunction,
		Name:        "Run",
		FilePath:    "services/order/main.go",
		StartLine:   3,
		Language:    basetypes.LanguageGo,
		ProjectID:   "wrong-project",
		WorkspaceID: "wrong-workspace",
		RepoPrefix:  "wrong-repo",
		Meta: map[string]any{
			basetypes.MetaProjectID:   "wrong-project",
			basetypes.MetaWorkspaceID: "wrong-workspace",
			basetypes.MetaRepoPrefix:  "wrong-repo",
		},
	}
	result := &basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}}
	idx := &Indexer{repoPrefix: "platform-repo", workspaceID: "workspace-a"}
	idx.Phase0PreScan(root)

	idx.applyIdentityScope(root, node.FilePath, result)

	parsed := basetypes.ParseUnifiedNodeID(node.ID)
	require.Equal(t, "services/order", node.ProjectID)
	require.Equal(t, "services/order", parsed.ProjectID)
	require.Equal(t, "platform-repo", node.Meta[basetypes.MetaRepoPrefix])
	require.Equal(t, "workspace-a", node.Meta[basetypes.MetaWorkspaceID])
	require.Equal(t, "services/order", node.Meta[basetypes.MetaProjectID])
}

func TestApplyIdentityScopeNormalizesPathSeparators(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example/repo\n"), 0o644))
	idx := &Indexer{repoPrefix: "repo", workspaceID: "workspace"}
	idx.Phase0PreScan(root)
	result := &basetypes.ExtractionResult{
		Nodes:       []*basetypes.Node{{Kind: basetypes.KindFunction, Name: "Run", FilePath: `services\order\main.go`}},
		Edges:       []*basetypes.Edge{{SourceFile: `services\order\main.go`}},
		ConstValues: []*basetypes.ConstValue{{FilePath: `services\order\main.go`}},
	}

	repairs := idx.applyIdentityScope(root, "services/order/main.go", result)
	require.Equal(t, 3, repairs.Paths)
	require.Greater(t, repairs.Total(), 0)
	require.Equal(t, "services/order/main.go", result.Nodes[0].FilePath)
	require.Equal(t, "services/order/main.go", result.Edges[0].SourceFile)
	require.Equal(t, "services/order/main.go", result.ConstValues[0].FilePath)
}
