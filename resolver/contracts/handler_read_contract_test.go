package contracts

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type handlerReadFailureGraph struct {
	graph_store.ContextGraphWriter
	edges  []*basetypes.Edge
	cause  error
	writes int
}

// GetInEdgesContext returns the backend receipt before strict provenance validation.
func (graph *handlerReadFailureGraph) GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error) {
	return graph.edges, graph.cause
}

// AddEdgeContext detects writes after a rejected read receipt.
func (graph *handlerReadFailureGraph) AddEdgeContext(context.Context, *basetypes.Edge) error {
	graph.writes++
	return nil
}

// TestHandlerBindingRejectsInvalidReadReceipt preserves read failures before route mutation.
func TestHandlerBindingRejectsInvalidReadReceipt(t *testing.T) {
	backendError := errors.New("backend read failed")
	for _, test := range []struct {
		name    string
		edges   []*basetypes.Edge
		cause   error
		want    error
		message string
	}{
		{name: "backend error", cause: backendError, want: backendError, message: "backend read failed"},
		{name: "missing origin", edges: []*basetypes.Edge{{Kind: basetypes.EdgeProvides, From: "other", To: "contract"}}, want: graph_store.ErrEdgeOriginMissing,
			message: graph_store.ErrEdgeOriginMissing.Error() + `: kind=provides from="other" to="contract"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := &handlerReadFailureGraph{edges: test.edges, cause: test.cause}
			err := addHandlerProvideEdge(t.Context(), graph, &basetypes.Node{ID: "action"}, &basetypes.Node{ID: "contract"})
			require.ErrorIs(t, err, test.want)
			require.EqualError(t, err, test.message)
			require.Zero(t, graph.writes)
		})
	}
}
