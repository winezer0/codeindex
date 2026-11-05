package traverse

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

type resultCaptureReader struct {
	graph_store.ContextNodeReader
	nodes     map[string]*basetypes.Node
	err       error
	requested []string
}

// GetNodesByIDsContext records one snapshot read and returns its exact error.
func (reader *resultCaptureReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	reader.requested = append([]string(nil), ids...)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return reader.nodes, reader.err
}

// TestCollectResultNodesRetainsIncompleteEvidence captures boundary identities and detaches nested data.
func TestCollectResultNodesRetainsIncompleteEvidence(t *testing.T) {
	maximum := 2
	source := &basetypes.Node{ID: "path", ArgCount: &basetypes.ArityRange{Min: 1, Max: &maximum}, AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeFile}},
		Meta: map[string]any{"nested": []any{map[string]any{"value": "original"}}}}
	reader := &resultCaptureReader{nodes: map[string]*basetypes.Node{"path": source, "missing": nil}}
	result := QueryResult{Paths: []Path{{Nodes: []string{"path", ""}}}, BoundaryPaths: []Path{{Nodes: []string{"path", "boundary"}}},
		Gaps: []graphquery.QueryGap{{From: "from", To: "to", BreakpointNodeID: "breakpoint", PrefixNodeIDs: []string{"path", "prefix"}, BoundaryEdge: &basetypes.Edge{From: "from", To: "edge-target"}}, {}}}
	groups := []graphquery.SeedCandidate{{Node: &basetypes.Node{ID: "seed"}}, {}, {Node: source}}
	nodes, err := CollectResultNodesContext(t.Context(), reader, result, groups)
	require.NoError(t, err)
	require.Equal(t, []string{"path", "boundary", "from", "to", "breakpoint", "prefix", "edge-target", "seed"}, reader.requested)
	require.Equal(t, map[string]*basetypes.Node{"path": source}, nodes)
	nodes["path"].Meta["nested"].([]any)[0].(map[string]any)["value"] = "changed"
	*nodes["path"].ArgCount.Max = 99
	nodes["path"].AccessScopes[0].Scope = "changed"
	require.Equal(t, "original", source.Meta["nested"].([]any)[0].(map[string]any)["value"])
	require.Equal(t, 2, *source.ArgCount.Max)
	require.Equal(t, []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeFile}}, source.AccessScopes)
}

// TestCollectResultNodesFailures preserves backend errors, cancellation and empty snapshots.
func TestCollectResultNodesFailures(t *testing.T) {
	failure := errors.New("snapshot unavailable")
	for _, test := range []struct {
		name   string
		reader *resultCaptureReader
		cancel bool
		want   error
	}{
		{name: "backend error", reader: &resultCaptureReader{err: failure}, want: failure},
		{name: "cancelled", reader: &resultCaptureReader{}, cancel: true, want: context.Canceled},
		{name: "empty snapshot", reader: &resultCaptureReader{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if test.cancel {
				cancel()
			}
			nodes, err := CollectResultNodesContext(ctx, test.reader, QueryResult{})
			require.ErrorIs(t, err, test.want)
			require.Nil(t, nodes)
		})
	}
	nodes, err := CollectResultNodesContext(t.Context(), nil, QueryResult{})
	require.NoError(t, err)
	require.Nil(t, nodes)
}
