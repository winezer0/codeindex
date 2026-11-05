package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type originReadFailure struct {
	graph_store.ContextGraphWriter
	mode string
	err  error
}

// GetNodeContext injects a backend node failure without changing the scope policy.
func (graph originReadFailure) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if graph.mode == "node" {
		return nil, graph.err
	}
	return graph.ContextGraphWriter.GetNodeContext(ctx, id)
}

// GetInEdgesContext injects a failure while checking competing definitions.
func (graph originReadFailure) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if graph.mode == "incoming" {
		return nil, graph.err
	}
	return graph.ContextGraphWriter.GetInEdgesContext(ctx, id)
}

// GetFileNodesContext injects a failure while checking object state writes.
func (graph originReadFailure) GetFileNodesContext(ctx context.Context, path string) ([]*basetypes.Node, error) {
	if graph.mode == "file" {
		return nil, graph.err
	}
	return graph.ContextGraphWriter.GetFileNodesContext(ctx, path)
}

// TestContentOriginBackendErrors prevents failed reads from being mistaken for a clean state.
func TestContentOriginBackendErrors(t *testing.T) {
	for _, mode := range []string{"node", "incoming", "file"} {
		t.Run(mode, func(t *testing.T) {
			graph := graph_memory.New()
			node := stateTestNode(t, "response")
			require.NoError(t, graph.AddNodeContext(t.Context(), node))
			use, origin := stateTestCall("Body", "Response", 10), stateTestCall("Receive", "Client", 2)
			use.Meta[basetypes.MetaCallReceiverValues] = []string{node.ID}
			origin.Meta[basetypes.MetaCallSiteID], origin.Meta[basetypes.MetaOccurrenceID] = "site", "occurrence"
			result := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, From: origin.To, To: node.ID, SourceFile: origin.SourceFile, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occurrence", basetypes.MetaReturnPosition: 0, basetypes.MetaReturnsToCall: true}}
			sentinel := errors.New("origin backend unavailable")
			pass := materializer{graph: originReadFailure{ContextGraphWriter: graph, mode: mode, err: sentinel}, used: map[string]int{}, files: map[string][]*basetypes.Node{}, policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }}}
			pass.indexReceiverState([]Invocation{{Call: origin, Results: []*basetypes.Edge{result}}})
			zero := 0
			condition := basetypes.ContentOrigin{Port: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}, Package: "github.com/go-resty/resty/v2", Receiver: "Client", Name: "Receive", Arity: &zero}
			known, err := pass.requiredOrigins(t.Context(), Invocation{Call: use}, []basetypes.ContentOrigin{condition}, 1)
			require.False(t, known)
			require.ErrorIs(t, err, sentinel)
		})
	}
}
