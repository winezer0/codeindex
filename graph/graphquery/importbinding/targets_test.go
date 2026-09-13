package importbinding_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveFileImportsRequiresUniqueUnitOwner verifies deterministic target ownership.
func TestResolveFileImportsRequiresUniqueUnitOwner(t *testing.T) {
	nodes := []*basetypes.Node{
		{Kind: basetypes.KindFile, FilePath: "src/a.go", UnitID: "unit-a", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope"},
		{Kind: basetypes.KindFile, FilePath: "src/b.go", UnitID: "unit-b", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope"},
		{Kind: basetypes.KindFile, FilePath: "src/b_test.go", UnitID: "unit-b", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope"},
		{Kind: basetypes.KindFile, FilePath: "other/a.go", UnitID: "unit-a", WorkspaceID: "ws", RepoPrefix: "other", ProjectID: ".", ScopeID: "scope"},
	}
	bindings := []graph_store.ImportBinding{
		{FilePath: "main.go", TargetUnitID: "unit-a", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope"},
		{FilePath: "other.go", TargetUnitID: "unit-b", WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "scope"},
	}
	require.Equal(t, []importbinding.ResolvedFileImport{{SourceFile: "main.go", TargetFile: "src/a.go"}}, importbinding.ResolveFileImports(nodes, bindings))
}
