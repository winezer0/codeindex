package traverse

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCandidateEvidenceReaders keeps query-facing support and conflict records intact after JSON transport.
func TestCandidateEvidenceReaders(t *testing.T) {
	supports := []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchCodeUnit, Reason: basetypes.ResolverReasonUnresolvedTarget}}
	exclusions := []basetypes.CandidateExclusion{{CandidateID: "excluded", Reason: basetypes.CandidateExclusionScopeConflict, Detail: "different scope"}}
	valid := &basetypes.Edge{Meta: map[string]any{
		basetypes.MetaResolutionSupports: supports, basetypes.MetaCandidateExclusions: exclusions,
		basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "actual", Supports: supports}},
	}}
	wire, err := json.Marshal(valid)
	require.NoError(t, err)
	var transported basetypes.Edge
	require.NoError(t, json.Unmarshal(wire, &transported))
	for _, test := range []struct {
		name  string
		edge  *basetypes.Edge
		valid bool
	}{
		{name: "nil"},
		{name: "absent", edge: &basetypes.Edge{}},
		{name: "malformed", edge: &basetypes.Edge{Meta: map[string]any{basetypes.MetaResolutionSupports: false, basetypes.MetaCandidateExclusions: false, basetypes.MetaCandidateEvidence: false}}},
		{name: "typed", edge: valid, valid: true},
		{name: "json transport", edge: &transported, valid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.valid {
				require.Equal(t, supports, ResolutionSupportsFromEdge(test.edge))
				require.Equal(t, exclusions, CandidateExclusionsFromEdge(test.edge))
				require.Equal(t, []string{"actual"}, ExplicitCandidateNodeIDsFromEdge(test.edge))
				return
			}
			require.Empty(t, ResolutionSupportsFromEdge(test.edge))
			require.Empty(t, CandidateExclusionsFromEdge(test.edge))
			require.Empty(t, ExplicitCandidateNodeIDsFromEdge(test.edge))
		})
	}
}
