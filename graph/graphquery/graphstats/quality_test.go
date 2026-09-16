package graphstats

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestPersistedEdgeState keeps candidate-bearing UNRS main edges unresolved.
func TestPersistedEdgeState(t *testing.T) {
	virtual := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	require.Equal(t, string(querypolicy.StateResolved), edgeState(&basetypes.Edge{To: "target"}))
	require.Equal(t, string(querypolicy.StateUnresolved), edgeState(&basetypes.Edge{To: virtual, Meta: map[string]any{basetypes.MetaCandidateCount: 2}}))
	require.Equal(t, string(querypolicy.StateUnresolved), edgeState(nil))
}

func TestCountVirtualTargetsDeduplicatesUNRSNodeIDs(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Body", PkgName: "research", Language: basetypes.LanguageGo}.ToNodeID()
	other := basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Writer", PkgName: "github.com/gin-gonic/gin", Language: basetypes.LanguageGo}.ToNodeID()
	edges := []*basetypes.Edge{
		{To: target}, {To: target}, {To: other}, {To: "NODE::resolved"},
	}
	if got := countVirtualTargets(edges); got != 2 {
		t.Fatalf("countVirtualTargets() = %d, want 2", got)
	}
}

// TestDimensions verifies deterministic top dimensions and metadata helpers.
func TestDimensions(t *testing.T) {
	nodes := make([]*basetypes.Node, 0, 13)
	for index := 0; index < 13; index++ {
		nodes = append(nodes, &basetypes.Node{ID: fmt.Sprint(index), PkgName: fmt.Sprint(index)})
	}
	top, count := topNodes(nodes, func(node *basetypes.Node) string { return node.PkgName })
	require.Len(t, top, 12)
	require.Equal(t, 13, count)
	require.Nil(t, optional(""))
	require.Equal(t, []string{"x"}, optional("x"))
	require.Equal(t, basetypes.OriginUnknown, display(""))
	require.Equal(t, "x", display("x"))
}

func TestUnresolvedEdgeStatsAndPackageGraphStats(t *testing.T) {
	missing := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	nodes := []*basetypes.Node{
		{ID: "caller", PkgName: "app", FilePath: "main.go"},
		{ID: "helper", PkgName: "app", FilePath: "helper.go"},
	}
	edges := []*basetypes.Edge{
		{From: "caller", To: missing, Kind: basetypes.EdgeCalls},
		{From: "helper", To: missing, Kind: basetypes.EdgeReferences},
	}
	nodesByID := indexNodes(nodes)
	kinds, packages, files := unresolvedEdgeStats(edges, nodesByID)
	require.Equal(t, map[string]int{"calls": 1, "references": 1}, kinds)
	require.Equal(t, map[string]int{"app": 2}, packages)
	require.Equal(t, map[string]int{"helper.go": 1, "main.go": 1}, files)
	nodeCounts, edgeCounts := topPackageGraphStats(nodes, edges, nodesByID)
	require.Equal(t, map[string]int{"app": 2}, nodeCounts)
	require.Equal(t, map[string]int{"app": 2}, edgeCounts)
}

// TestPackageCountsSeparateCalledExternalPackages verifies source-based package categories.
func TestPackageCountsSeparateCalledExternalPackages(t *testing.T) {
	unresolvedDependency := basetypes.ToNode{
		NodeKind: basetypes.KindMethod,
		Name:     "Run",
		PkgName:  "github.com/acme/unresolved",
	}.ToNodeID()
	nodes := []*basetypes.Node{
		{ID: "local", PkgName: "app", ModuleClass: basetypes.ModuleLocalProject},
		{ID: "stdlib", PkgName: "net/http", ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal},
		{ID: "dependency", PkgName: "github.com/acme/lib", ModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal},
		{ID: "system", PkgName: "libc", ModuleClass: basetypes.ModuleSystem, ResolutionState: basetypes.ResolutionExternal},
		{ID: "unknown", PkgName: "mystery", ResolutionState: basetypes.ResolutionExternal},
	}
	edges := []*basetypes.Edge{
		{From: "local", To: "stdlib", Kind: basetypes.EdgeCalls},
		{From: "local", To: "dependency", Kind: basetypes.EdgeCalls},
		{From: "local", To: "system", Kind: basetypes.EdgeCalls},
		{From: "local", To: "unknown", Kind: basetypes.EdgeCalls},
		{From: "local", To: unresolvedDependency, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleDependency},
	}
	bindings := []graph_store.ImportBinding{
		{ImportPath: "github.com/acme/imported", ModuleClass: basetypes.ModuleDependency},
	}
	require.Equal(t, []int{1, 1, 3}, func() []int {
		internal, stdlib, dependency := packageCounts(nodes, edges, bindings)
		return []int{internal, stdlib, dependency}
	}())
}
