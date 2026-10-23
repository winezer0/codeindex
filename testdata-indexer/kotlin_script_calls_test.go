package testdata_indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexer_KotlinBuildScriptCalls preserves real DSL calls without inventing Gradle receiver types.
func TestIndexer_KotlinBuildScriptCalls(t *testing.T) {
	edges, nodes, _, _, _, failed, _, _ := indexerRun(t, otherFixturePath("build-identity-multi-project", "kotlin", "tests"))
	require.Zero(t, failed)
	byID := make(map[string]*basetypes.Node)
	for _, node := range nodes {
		byID[node.ID] = node
	}
	want := map[string]struct{ line, col int }{"dependencies": {2, 1}, "implementation": {3, 5}, "project": {3, 20}}
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || edge.SourceFile != "build.gradle.kts" {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		at, exists := want[target.Name]
		require.True(t, exists, "unexpected script call: %s", target.Name)
		delete(want, target.Name)
		require.Equal(t, at.line, edge.Line)
		require.Equal(t, at.col, edge.SourceCol)
		require.Equal(t, basetypes.ArityPtr(basetypes.ExactArity(1)), edge.ArgCount)
		require.Equal(t, basetypes.KindFunction, target.NodeKind)
		require.False(t, basetypes.IsResolvedTarget(edge.To))
		require.Equal(t, basetypes.ResolutionUnresolved, basetypes.EffectiveEdgeResolutionState(edge))
		require.NotNil(t, byID[edge.From])
		require.Equal(t, basetypes.KindFile, byID[edge.From].Kind)
		require.Equal(t, "build.gradle.kts", byID[edge.From].FilePath)
	}
	require.Empty(t, want)
}
