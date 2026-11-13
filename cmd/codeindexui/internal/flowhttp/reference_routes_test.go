package flowhttp

import (
	"slices"
	"testing"

	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestMatchesOptionalProjectUsesScopeID(t *testing.T) {
	node := &graphview.Node{WorkspaceID: "ws", RepoPrefix: "repo", ProjectID: ".", ScopeID: "s_expected"}
	if !matchesOptionalProject(node, "ws", "repo", ".", "s_expected") {
		t.Fatal("matching ScopeID should include flow endpoint")
	}
	if matchesOptionalProject(node, "ws", "repo", ".", "s_other") {
		t.Fatal("different ScopeID should exclude flow endpoint")
	}
}

func TestSourceSinkTraversalDelegatesProjectionBridges(t *testing.T) {
	got := sourceSinkTraversalKinds([]string{string(basetypes.EdgeCalls)})
	want := []string{string(basetypes.EdgeCalls)}
	if !slices.Equal(got, want) {
		t.Fatalf("sourceSinkTraversalKinds() = %v, want %v", got, want)
	}
}
