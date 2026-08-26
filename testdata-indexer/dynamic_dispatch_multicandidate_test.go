package testdata_indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestIndexer_DynamicDispatchTypeScriptMultiCandidate(t *testing.T) {
	root := filepath.Join(filepath.Dir(indexerGoRepoRootDir(t)), "mgsast", "testdata", "ts-backend")
	edges, nodes, _, _, _, failed, _, _ := indexerRun(t, root)
	require.Zero(t, failed)

	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	var dynamicEdges []*basetypes.Edge
	for _, edge := range edges {
		fact := basetypes.DynamicCallFactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges = append(dynamicEdges, edge)
		require.NotNil(t, edge.Meta)
		candidateIDs, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
		require.Len(t, candidateIDs, 2, "bounded candidates for %s", edge.SourceFile)
		require.True(t, basetypes.IsUnresolvedTarget(edge.To), "dynamic main edge must remain unresolved")
		types := make([]string, 0, len(candidateIDs))
		for _, id := range candidateIDs {
			node := byID[id]
			require.NotNil(t, node, "candidate node %s", id)
			types = append(types, node.TypeName)
		}
		require.ElementsMatch(t, []string{"AuditService", "ConsoleService"}, types)
	}
	require.Len(t, dynamicEdges, 1)
}

func TestIndexer_DynamicDispatchTypeScriptImportedCandidate(t *testing.T) {
	root := filepath.Join(filepath.Dir(indexerGoRepoRootDir(t)), "mgsast", "testdata", "ts-import-dispatch")
	edges, nodes, _, _, _, failed, _, _ := indexerRun(t, root)
	require.Zero(t, failed)

	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	var dynamicEdges int
	for _, edge := range edges {
		fact := basetypes.DynamicCallFactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges++
		require.True(t, basetypes.IsUnresolvedTarget(edge.To), "dynamic main edge must remain unresolved")
		candidateIDs, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
		require.Len(t, candidateIDs, 1)
		candidate := byID[candidateIDs[0]]
		require.NotNil(t, candidate)
		require.Equal(t, "a.ts", filepath.Base(candidate.FilePath))
		require.Equal(t, "Service", candidate.TypeName)
		require.Equal(t, "run", candidate.Name)
	}
	require.Equal(t, 1, dynamicEdges)
}

func TestIndexer_DynamicDispatchTypeScriptShadowedImportHasNoCandidate(t *testing.T) {
	root := filepath.Join(filepath.Dir(indexerGoRepoRootDir(t)), "mgsast", "testdata", "ts-import-shadow")
	edges, _, _, _, _, failed, _, _ := indexerRun(t, root)
	require.Zero(t, failed)

	var dynamicEdges int
	for _, edge := range edges {
		fact := basetypes.DynamicCallFactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges++
		require.True(t, basetypes.IsUnresolvedTarget(edge.To))
		require.Equal(t, true, edge.Meta[basetypes.MetaImportShadowed])
		candidateIDs, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
		require.Empty(t, candidateIDs)
	}
	require.Equal(t, 1, dynamicEdges)
}
