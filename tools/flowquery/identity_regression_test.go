package flowquery

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestProjectedBindingsHaveUniqueEvidenceIDs checks the complete public projection and references.
func TestProjectedBindingsHaveUniqueEvidenceIDs(t *testing.T) {
	for _, key := range []string{basetypes.MetaContainerKey, basetypes.MetaFieldPath, basetypes.MetaMemoryLocation, basetypes.MetaFrameworkRegistrationID, "future_binding"} {
		t.Run(key, func(t *testing.T) {
			ctx := context.Background()
			store := graph_memory.New()
			require.NoError(t, store.AddBatchContext(ctx, []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}}, nil))
			service := &Service{store: store}
			first := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTResolved, Meta: map[string]any{key: "first"}}
			second := *first
			second.Meta = map[string]any{key: "second"}
			var priorIDs []string
			for _, edges := range [][]*basetypes.Edge{{first, &second}, {&second, first}} {
				result, err := service.project(ctx, projectionInput{
					Request:  toolscontract.FlowPathRequest{SourceIDs: []string{"a"}, TargetIDs: []string{"b"}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint}},
					Existing: map[string]bool{"a": true, "b": true},
					Traced: flowresult.Result{Paths: []graphquery.Path{
						{Nodes: []string{"a", "b"}, Edges: []*basetypes.Edge{edges[0]}},
						{Nodes: []string{"a", "b"}, Edges: []*basetypes.Edge{edges[1]}},
					}},
				})
				require.NoError(t, err)
				require.Len(t, result.Paths, 2)
				require.NotEqual(t, result.Paths[0].ID, result.Paths[1].ID)
				require.Len(t, result.Edges, 2)
				require.NotEqual(t, result.Edges[0].ID, result.Edges[1].ID)
				ids := []string{result.Paths[0].ID, result.Paths[1].ID}
				require.ElementsMatch(t, ids, result.Pairs[0].PathIDs)
				if priorIDs != nil {
					require.ElementsMatch(t, priorIDs, ids)
				}
				priorIDs = ids
			}
		})
	}
}

// TestEvidenceAnnotationsMergeWithoutLosingSources keeps diagnostics outside binding identity.
func TestEvidenceAnnotationsMergeWithoutLosingSources(t *testing.T) {
	store := graph_memory.New()
	service := &Service{store: store}
	first := toolscontract.EdgeInfo{From: "a", To: "b", Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaResolverReason: "z"}, Vias: []string{basetypes.ViaGRPCStub}}
	second := first
	second.Meta = map[string]any{basetypes.MetaResolverReason: "a"}
	second.Vias = []string{basetypes.ViaTemporalStub}
	evidence := toolscontract.FlowEvidence{Edges: []toolscontract.EdgeInfo{first, second}}
	require.NoError(t, service.materializeEvidence(context.Background(), &evidence, nil))
	require.Len(t, evidence.Edges, 1)
	require.Equal(t, []string{"a", "z"}, evidence.Edges[0].Meta[edgeidentity.MetaResolverReasons])
	require.ElementsMatch(t, []string{basetypes.ViaGRPCStub, basetypes.ViaTemporalStub}, evidence.Edges[0].Vias)
	require.Equal(t, "z", first.Meta[basetypes.MetaResolverReason])
	evidence.Edges[0].Meta["invalid"] = make(chan int)
	err := service.materializeEvidence(context.Background(), &evidence, nil)
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	_, err = edgeInfoIdentity(evidence.Edges)
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
}
