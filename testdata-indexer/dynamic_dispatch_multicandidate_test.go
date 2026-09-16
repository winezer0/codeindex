package testdata_indexer_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

func TestIndexer_DynamicDispatchTypeScriptMultiCandidate(t *testing.T) {
	root := otherFixturePath("ts-backend")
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
		fact := dynamicdispatch.FactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges = append(dynamicEdges, edge)
		require.NotNil(t, edge.Meta)
		candidateIDs := dynamicCandidateIDs(t, edge)
		require.True(t, basetypes.HasAuditCandidateEvidence(edge), "dynamic alternatives must remain audit evidence")
		require.False(t, basetypes.HasTargetSelectionCandidateEvidence(edge))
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
	root := otherFixturePath("ts-import-dispatch")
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
		fact := dynamicdispatch.FactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges++
		require.True(t, basetypes.IsUnresolvedTarget(edge.To), "dynamic main edge must remain unresolved")
		require.True(t, basetypes.HasAuditCandidateEvidence(edge))
		require.False(t, basetypes.HasTargetSelectionCandidateEvidence(edge))
		candidateIDs := dynamicCandidateIDs(t, edge)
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
	root := otherFixturePath("ts-import-shadow")
	edges, _, _, _, _, failed, _, _ := indexerRun(t, root)
	require.Zero(t, failed)
	var dynamicEdges int
	for _, edge := range edges {
		fact := dynamicdispatch.FactFromEdge(edge)
		if !fact.IsDynamic() {
			continue
		}
		dynamicEdges++
		require.True(t, basetypes.IsUnresolvedTarget(edge.To))
		require.Equal(t, true, edge.Meta[basetypes.MetaImportShadowed])
		candidateIDs := dynamicCandidateIDs(t, edge)
		require.Empty(t, candidateIDs)
	}
	require.Equal(t, 1, dynamicEdges)
}

func dynamicCandidateIDs(t *testing.T, edge *basetypes.Edge) []string {
	t.Helper()
	evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
	require.NoError(t, err)
	ids := make([]string, 0, len(evidence))
	for _, candidate := range evidence {
		ids = append(ids, candidate.CandidateID)
	}
	return ids
}
