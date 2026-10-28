package graph_memory

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// WithContextReadSession reads an isolated snapshot so atomic publication cannot split a session.
func (g *Graph) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if fn == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	snapshot, err := g.CloneContext(ctx)
	if err != nil {
		return err
	}
	return fn(snapshot)
}
