package storetest_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

// TestPersistedKeyDoesNotBypassBatchValidation keeps identity calculation separate
// from validation and protects complete preexisting facts when a batch is rejected.
func TestPersistedKeyDoesNotBypassBatchValidation(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			g := newRewriteStore(t, backend)
			scopeID, err := scope.BuildScopeID("key-validation", "repo", ".")
			require.NoError(t, err)
			makeNode := func(name string, kind basetypes.NodeKind, line int) *basetypes.Node {
				node := &basetypes.Node{
					Kind: kind, Name: name, FilePath: "main.go", StartLine: line, StartCol: 1,
					WorkspaceID: "key-validation", RepoPrefix: "repo", ProjectID: ".", ScopeID: scopeID,
					Meta: map[string]any{basetypes.MetaDoc: "persisted " + name},
				}
				node.InitNodeID()
				return node
			}
			caller := makeNode("Caller", basetypes.KindFunction, 1)
			callee := makeNode("Callee", basetypes.KindFunction, 10)
			constant := makeNode("Value", basetypes.KindConstant, 20)
			unresolved := (basetypes.ToNode{
				NodeKind: basetypes.KindFunction, Name: "External", ScopeID: scopeID,
			}).ToNodeID()
			resolved := &basetypes.Edge{
				From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls,
				SourceFile: "main.go", Line: 2, SourceCol: 3,
				Origin: basetypes.OriginASTResolved, Vias: []string{"ast"},
				Meta: map[string]any{basetypes.MetaDoc: "complete edge evidence"},
			}
			sibling := graph_store.CloneEdge(resolved)
			sibling.SourceCol++
			external := graph_store.CloneEdge(resolved)
			external.To, external.Line = unresolved, 3
			seedEdges := []*basetypes.Edge{resolved, sibling, external}
			for _, edge := range seedEdges {
				key, lightweight := basetypes.NormalizedEdgeKeyOf(edge)
				require.True(t, lightweight)
				require.Equal(t, edge.To, key.To)
			}
			require.NoError(t, g.AddBatchContext(t.Context(), []*basetypes.Node{caller, callee, constant}, seedEdges))
			require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), scopeID, "main.go", []graph_store.ConstantValueRow{{
				NodeID: constant.ID, FilePath: "main.go", Value: "original constant sidecar",
			}}))
			beforeNodes, err := g.AllNodesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, beforeNodes, 3)
			for index, node := range beforeNodes {
				beforeNodes[index] = graph_store.CloneNode(node)
			}
			beforeEdges, err := g.AllEdgesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, beforeEdges, 3)
			for index, edge := range beforeEdges {
				beforeEdges[index] = graph_store.CloneEdge(edge)
			}
			beforeConstants, err := g.ConstantValuesByNodeIDsContext(t.Context(), scopeID, []string{constant.ID})
			require.NoError(t, err)
			require.Equal(t, map[string]string{constant.ID: "original constant sidecar"}, beforeConstants)
			beforeRevision, err := g.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			orphan := makeNode("NotPersisted", basetypes.KindFunction, 30)
			for _, test := range []struct {
				name string
				edit func(*basetypes.Edge)
				want error
			}{
				{"empty target", func(edge *basetypes.Edge) { edge.To = "" }, graph_store.ErrPersistedEdgeEndpoint},
				{"malformed target", func(edge *basetypes.Edge) { edge.To = "NODE::malformed" }, graph_store.ErrPersistedEdgeEndpoint},
				{"missing resolved target", func(edge *basetypes.Edge) { edge.To = orphan.ID }, graph_store.ErrPersistedEdgeEndpoint},
				{"unresolved source", func(edge *basetypes.Edge) { edge.From = unresolved }, graph_store.ErrPersistedEdgeEndpoint},
				{"projection kind", func(edge *basetypes.Edge) { edge.Kind = basetypes.EdgeMethodDispatchTo }, graph_store.ErrProjectionEdgePersistence},
				{"projection metadata", func(edge *basetypes.Edge) {
					edge.Meta[basetypes.MetaQueryCandidateBranch] = true
				}, graph_store.ErrProjectionEdgePersistence},
			} {
				t.Run(test.name, func(t *testing.T) {
					edge := graph_store.CloneEdge(resolved)
					test.edit(edge)
					key, lightweight := basetypes.NormalizedEdgeKeyOf(edge)
					require.True(t, lightweight, "a usable key does not certify endpoint validity")
					require.Equal(t, edge.From, key.From)
					require.Equal(t, edge.To, key.To)
					edges := graphrelations.DeduplicatePersistedEdges([]*basetypes.Edge{edge, graph_store.CloneEdge(edge)})
					require.Len(t, edges, 1)
					require.Equal(t, key, basetypes.EdgeKeyOf(edges[0]))
					probe := makeNode("RejectedBatchNode", basetypes.KindFunction, 40)
					require.ErrorIs(t, g.AddBatchContext(t.Context(), []*basetypes.Node{probe}, edges), test.want)
					nodes, err := g.AllNodesContext(t.Context())
					require.NoError(t, err)
					require.ElementsMatch(t, beforeNodes, nodes)
					persistedEdges, err := g.AllEdgesContext(t.Context())
					require.NoError(t, err)
					require.ElementsMatch(t, beforeEdges, persistedEdges)
					constants, err := g.ConstantValuesByNodeIDsContext(t.Context(), scopeID, []string{constant.ID})
					require.NoError(t, err)
					require.Equal(t, beforeConstants, constants)
					revision, err := g.ProjectionRevisionContext(t.Context())
					require.NoError(t, err)
					require.Equal(t, beforeRevision, revision)
				})
			}
		})
	}
}
