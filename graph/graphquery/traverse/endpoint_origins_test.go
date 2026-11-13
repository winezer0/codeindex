package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestShiftedTargetDiagnosticScope keeps gaps tied to the original selected endpoint.
func TestShiftedTargetDiagnosticScope(t *testing.T) {
	for _, tt := range []struct {
		name string
		gap  QueryGap
		want bool
	}{
		{"other branch", QueryGap{PrefixNodeIDs: []string{"Write", "file", "ReadFile"}}, false},
		{"selected branch", QueryGap{PrefixNodeIDs: []string{"Write", "result", "Output"}}, true},
		{"boundary reaches origin", QueryGap{PrefixNodeIDs: []string{"Write", "result"}, BoundaryEdge: &basetypes.Edge{From: "Output", To: "result"}}, true},
		{"unlocated", QueryGap{Code: gapCallSiteMissing}, true},
		{"bare root", QueryGap{PrefixNodeIDs: []string{"Write"}}, true},
		{"foreign operation at root", QueryGap{PrefixNodeIDs: []string{"Write"}, Diagnostic: &basetypes.StageDiagnostic{NodeID: "foreign"}}, false},
		{"foreign boundary at root", QueryGap{PrefixNodeIDs: []string{"Write"}, BoundaryEdge: &basetypes.Edge{From: "file", To: "Write"}}, false},
		{"selected boundary at root", QueryGap{PrefixNodeIDs: []string{"Write"}, BoundaryEdge: &basetypes.Edge{From: "result", To: "Write"}}, true},
		{"budget", QueryGap{PrefixNodeIDs: []string{"Write", "file"}, Code: basetypes.GapValueContextBudget}, true},
		{"truncation", QueryGap{PrefixNodeIDs: []string{"Write", "file"}, Truncated: true}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			origins := map[string][]string{"Write": {"Output"}}
			paths := []Path{{Nodes: []string{"Output", "result", "Write"}}}
			got := filterTargetOriginGaps([]QueryGap{tt.gap}, paths, true, origins)
			if tt.want {
				require.Equal(t, []QueryGap{tt.gap}, got)
			} else {
				require.Empty(t, got)
			}
			require.Equal(t, []QueryGap{tt.gap}, filterTargetOriginGaps([]QueryGap{tt.gap}, paths, true, nil))
		})
	}
}

// TestShiftedTargetOrigins checks offsets without accepting other users of a shared sink.
func TestShiftedTargetOrigins(t *testing.T) {
	for _, tt := range []struct {
		name    string
		path    Path
		origins []string
		want    bool
	}{
		{"return chain", Path{Nodes: []string{"Output", "result", "Write"}}, []string{"Output"}, true},
		{"unrelated read", Path{Nodes: []string{"ReadFile", "file", "Write"}}, []string{"Output"}, false},
		{"direct Write selection", Path{Nodes: []string{"ReadFile", "file", "Write"}}, []string{"Output", "Write"}, true},
		{"owner offset", Path{Nodes: []string{"ReadFile", "file", "Write"}, Edges: []*basetypes.Edge{{Meta: map[string]any{basetypes.MetaCallerCallable: "handler"}}}}, []string{"handler"}, true},
		{"other owner", Path{Nodes: []string{"ReadFile", "file", "Write"}, Edges: []*basetypes.Edge{{Meta: map[string]any{basetypes.MetaCallerCallable: "other"}}}}, []string{"handler"}, false},
		{"empty origins", Path{Nodes: []string{"ReadFile", "Write"}}, nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			origins := map[string][]string{"Write": tt.origins}
			require.Equal(t, tt.want, pathMatchesTargetOrigins(tt.path, false, origins))
			require.Equal(t, tt.want, pathMatchesTargetOrigins(reversePath(tt.path), true, origins))
		})
	}
}

// TestModelOriginRequiresActualInvocation prevents a catalog label from fabricating an anchor.
func TestModelOriginRequiresActualInvocation(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeValueFlow, Meta: map[string]any{
		basetypes.MetaCalleeTarget: "Output", basetypes.MetaCallerCallable: "owner",
		basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ", basetypes.MetaReturnPosition: 0,
		basetypes.MetaContentModel: "model",
	}}
	path := Path{Nodes: []string{"input", "result", "Write"}, Edges: []*basetypes.Edge{edge}}
	require.True(t, pathMatchesTargetOrigins(path, false, map[string][]string{"Write": {"Output"}}))
	gap := QueryGap{PrefixNodeIDs: []string{"Write", "result"}}
	require.Equal(t, []QueryGap{gap}, filterTargetOriginGaps([]QueryGap{gap}, []Path{path}, true, map[string][]string{"Write": {"Output"}}))
	boundary := QueryGap{PrefixNodeIDs: []string{"Write", "result"}, BoundaryEdge: edge}
	require.Equal(t, []QueryGap{boundary}, filterTargetOriginGaps([]QueryGap{boundary}, nil, true, map[string][]string{"Write": {"Output"}}))
	delete(edge.Meta, basetypes.MetaOccurrenceID)
	require.False(t, pathMatchesTargetOrigins(path, false, map[string][]string{"Write": {"Output"}}))
}
