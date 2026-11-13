package toolscontract

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery/edgeidentity"
	"github.com/winezer0/parser/basetypes"
)

// TestEvidenceAndCoverageIdentityBoundaries distinguishes bindings, positions, and annotations.
func TestEvidenceAndCoverageIdentityBoundaries(t *testing.T) {
	base := EdgeInfo{From: "a", To: "b", Kind: basetypes.EdgeCalls, CallSiteID: "first", Line: 8,
		Meta: map[string]any{basetypes.MetaCallSiteID: "first", basetypes.MetaResolverReason: "one"}}
	other := base
	other.Line, other.CallSiteID = 10, "second"
	other.Meta = map[string]any{basetypes.MetaCallSiteID: "second", basetypes.MetaResolverReason: "two"}
	first, err := base.EvidenceIdentity()
	require.NoError(t, err)
	second, err := other.EvidenceIdentity()
	require.NoError(t, err)
	require.NotEqual(t, first, second)
	require.Equal(t, base.CoverageIdentity(), other.CoverageIdentity())
	for _, edit := range []func(*EdgeInfo){
		func(e *EdgeInfo) { e.FrameworkRegistrationID = "registration" },
		func(e *EdgeInfo) { e.FrameworkRuntimeEntryID = "runtime" },
		func(e *EdgeInfo) { e.FrameworkBindingStatus = "potential" },
		func(e *EdgeInfo) { e.CandidateNodeIDs = []string{"alternative"} },
		func(e *EdgeInfo) { e.CandidateEvidence = []basetypes.CandidateEvidence{{CandidateID: "alternative"}} },
	} {
		changed := base
		edit(&changed)
		identity, err := changed.EvidenceIdentity()
		require.NoError(t, err)
		require.NotEqual(t, first, identity)
		require.NotEqual(t, base.CoverageIdentity(), changed.CoverageIdentity())
	}
	for _, key := range []string{basetypes.MetaArgIndex, basetypes.MetaFieldPath, basetypes.MetaContainerKey, basetypes.MetaMemoryLocation, basetypes.MetaQueryCandidateBranch, basetypes.MetaReturnUsage, "future_binding"} {
		t.Run(key, func(t *testing.T) {
			changed := base
			changed.Meta = map[string]any{basetypes.MetaCallSiteID: "first", key: "other"}
			identity, err := changed.EvidenceIdentity()
			require.NoError(t, err)
			require.NotEqual(t, first, identity)
			require.NotEqual(t, base.CoverageIdentity(), changed.CoverageIdentity())
		})
	}
	base.Kind, other.Kind = basetypes.EdgeArgOf, basetypes.EdgeArgOf
	require.NotEqual(t, base.CoverageIdentity(), other.CoverageIdentity())
	encoded, err := json.Marshal(base)
	require.NoError(t, err)
	var restored EdgeInfo
	require.NoError(t, json.Unmarshal(encoded, &restored))
	first, err = base.EvidenceIdentity()
	require.NoError(t, err)
	second, err = restored.EvidenceIdentity()
	require.NoError(t, err)
	require.Equal(t, first, second)
	other.Meta = map[string]any{"invalid": make(chan int)}
	_, err = other.EvidenceIdentity()
	require.ErrorIs(t, err, edgeidentity.ErrInvalidMetadata)
	require.Empty(t, other.CoverageIdentity())
}
