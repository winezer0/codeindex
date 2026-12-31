package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateReverseReadPreservesEvidenceFiltering excludes unrelated and resolved records.
func TestCandidateReverseReadPreservesEvidenceFiltering(t *testing.T) {
	unresolved := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run"}).InitToNodeID()
	meta := map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
		{CandidateID: "target", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchName, Reason: "test"}}},
	}}
	for _, sample := range []struct {
		name   string
		target string
		meta   map[string]any
		want   bool
	}{
		{name: "matching unresolved", target: unresolved, meta: meta, want: true},
		{name: "resolved", target: "resolved", meta: meta},
		{name: "no evidence", target: unresolved},
		{name: "malformed evidence", target: unresolved, meta: map[string]any{basetypes.MetaCandidateEvidence: 1}},
	} {
		t.Run(sample.name, func(t *testing.T) {
			graph := New()
			graph.addBatch(nil, []*basetypes.Edge{{From: "caller", To: sample.target, Kind: basetypes.EdgeCalls, Meta: sample.meta}})
			matches, err := graph.CandidateEdgesByTargetIDsContext(t.Context(), []string{"target", "target", ""})
			require.NoError(t, err)
			if !sample.want {
				require.Empty(t, matches)
				return
			}
			require.Len(t, matches, 1)
			require.Equal(t, unresolved, matches[0].To)
			matches, err = graph.CandidateEdgesByTargetIDsContext(t.Context(), []string{"unrelated"})
			require.NoError(t, err)
			require.Empty(t, matches)
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := New().CandidateEdgesByTargetIDsContext(ctx, []string{"target"})
	require.ErrorIs(t, err, context.Canceled)
}
