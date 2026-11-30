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
	snapshot, err := g.cloneIndexedReadSnapshot(ctx)
	if err != nil {
		return err
	}
	// A read lease preserves its owner's identity; writable staging clones do not.
	snapshot.snapshotNamespace = g.snapshotNamespace
	return fn(snapshot)
}

// SnapshotIdentityContext identifies this backend and its current analysis revision.
func (g *Graph) SnapshotIdentityContext(ctx context.Context) (string, error) {
	return graph_store.NamespacedSnapshotIdentity(ctx, g, g.snapshotNamespace)
}
