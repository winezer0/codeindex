package resolution

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCopyTargetSelectionEvidence preserves full diagnostics without sharing mutable candidate records.
func TestCopyTargetSelectionEvidence(t *testing.T) {
	for _, test := range []struct {
		name string
		meta map[string]any
	}{
		{name: "candidates", meta: map[string]any{
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "actual", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchCodeUnit, Reason: basetypes.ResolverReasonUnresolvedTarget}}}},
			basetypes.MetaCandidateCount:    1, basetypes.MetaCandidateTotal: 1,
		}},
		{name: "truncated", meta: map[string]any{basetypes.MetaCandidateCount: 0, basetypes.MetaCandidateTotal: 65, basetypes.MetaCandidateLimit: 64, basetypes.MetaCandidateTruncated: true}},
		{name: "cleared"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := &basetypes.Edge{Meta: test.meta}
			target := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateSource: "stale", basetypes.MetaArgIndex: 2}}
			require.True(t, CopyTargetSelectionEvidence(target, source))
			require.Equal(t, 2, target.Meta[basetypes.MetaArgIndex])
			require.NotContains(t, target.Meta, basetypes.MetaCandidateSource)
			for key, value := range test.meta {
				require.Equal(t, value, target.Meta[key])
			}
			require.False(t, CopyTargetSelectionEvidence(target, source))
			if candidates, ok := target.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence); ok {
				candidates[0].Supports[0].Reason = "changed"
				require.Equal(t, basetypes.ResolverReasonUnresolvedTarget, source.Meta[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)[0].Supports[0].Reason)
			}
		})
	}
	require.False(t, CopyTargetSelectionEvidence(nil, &basetypes.Edge{}))
	require.False(t, CopyTargetSelectionEvidence(&basetypes.Edge{}, nil))
	empty := &basetypes.Edge{}
	require.True(t, CopyTargetSelectionEvidence(empty, &basetypes.Edge{}))
	require.False(t, CopyTargetSelectionEvidence(empty, &basetypes.Edge{}))
}
