package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectionRevisionTracksEvidenceChanges(t *testing.T) {
	ctx := context.Background()
	store := New()
	edge := &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls}
	require.NoError(t, store.AddEdgeContext(ctx, edge))
	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)

	changed, err := store.SetEdgeProvenanceContext(ctx, edge, basetypes.OriginLSPResolved)
	require.NoError(t, err)
	require.True(t, changed)
	afterProvenance, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterProvenance, before)

	edge.Meta = map[string]any{"reason": "updated"}
	require.NoError(t, store.PersistEdgeAttributesContext(ctx, edge))
	afterEvidence, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterEvidence, afterProvenance)
}
