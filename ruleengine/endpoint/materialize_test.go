package endpoint

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestPatternMaterialization preserves full selected evidence while enumerating identities only.
func TestPatternMaterialization(t *testing.T) {
	wanted := toolscontract.NodeInfo{ID: "wanted", Name: "Handler", Kind: basetypes.KindFunction,
		Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: []string{"selected evidence"}}}
	other := wanted
	other.ID, other.Name = "other", "Unused"
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {
		CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "frozen"},
		Nodes:             []toolscontract.NodeInfo{other, wanted},
	}}}
	actual, err := Discover(t.Context(), source, Request{Selector: "Handler"})
	require.NoError(t, err)
	require.False(t, actual.Incomplete)
	require.Equal(t, []toolscontract.SymbolCandidate{{Node: wanted, MatchReason: patternMatchReason, IdentityConstrained: true}}, actual.Candidates)
	require.True(t, source.requests[0].IdentityOnly)
	require.Equal(t, []toolscontract.NodeBatchRequest{{IDs: []string{"wanted"}, ExpectedSnapshotIdentity: "frozen"}}, source.batchRequests)
}

// TestPatternMaterializationFailures never converts missing, foreign or corrupt evidence into success.
func TestPatternMaterializationFailures(t *testing.T) {
	node := toolscontract.NodeInfo{ID: "wanted", Name: "Handler", Kind: basetypes.KindFunction}
	failure := errors.New("invalid persisted evidence")
	for _, tc := range []struct {
		name    string
		batch   toolscontract.NodeBatchResult
		failure error
		want    error
	}{
		{"read", toolscontract.NodeBatchResult{}, failure, failure},
		{"foreign", toolscontract.NodeBatchResult{SnapshotIdentity: "other", Nodes: []toolscontract.NodeInfo{node}}, nil, toolscontract.ErrRevisionMismatch},
		{"missing", toolscontract.NodeBatchResult{SnapshotIdentity: "frozen", MissingIDs: []string{"wanted"}}, nil, toolscontract.ErrNodeNotFound},
		{"empty", toolscontract.NodeBatchResult{SnapshotIdentity: "frozen"}, nil, toolscontract.ErrNodeNotFound},
		{"wrong_id", toolscontract.NodeBatchResult{SnapshotIdentity: "frozen", Nodes: []toolscontract.NodeInfo{{ID: "other"}}}, nil, toolscontract.ErrRevisionMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := &querySource{batchResult: &tc.batch, batchErr: tc.failure, pages: map[int]toolscontract.NodeCatalogResult{0: {
				CatalogPageResult: toolscontract.CatalogPageResult{SnapshotIdentity: "frozen"}, Nodes: []toolscontract.NodeInfo{node},
			}}}
			actual, err := Discover(t.Context(), source, Request{Selector: "Handler"})
			require.ErrorIs(t, err, tc.want)
			require.True(t, actual.Incomplete)
			require.Equal(t, toolscontract.SymbolResolutionStateIncomplete, actual.Resolution.ResolutionState)
			require.False(t, actual.Resolution.Truncated)
			require.Equal(t, node, actual.Candidates[0].Node)
		})
	}
}

// TestPatternUnversionedMaterialization refuses an unpinned second read.
func TestPatternUnversionedMaterialization(t *testing.T) {
	node := toolscontract.NodeInfo{ID: "wanted", Name: "Handler", Kind: basetypes.KindFunction}
	source := &querySource{pages: map[int]toolscontract.NodeCatalogResult{0: {Nodes: []toolscontract.NodeInfo{node}}}}
	result, err := Discover(t.Context(), source, Request{Selector: "Handler"})
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
	require.True(t, result.Incomplete)
	require.Empty(t, source.batchRequests)
}
