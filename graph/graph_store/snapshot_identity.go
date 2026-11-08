package graph_store

import (
	"context"
	"crypto/rand"
)

const snapshotIdentitySeparator = ":"

// NewSnapshotNamespace allocates an opaque identity for one backend lifetime.
// Reopening a store intentionally invalidates caches because projection counters are not persisted.
func NewSnapshotNamespace() string { return rand.Text() }

// NamespacedSnapshotIdentity combines backend ownership with its local analysis revision.
func NamespacedSnapshotIdentity(ctx context.Context, reader ContextProjectionRevisionReader, namespace string) (string, error) {
	revision, err := CurrentAnalysisRevision(ctx, reader)
	if err != nil {
		return "", err
	}
	return namespace + snapshotIdentitySeparator + revision.CacheKey(), nil
}

// ContextSnapshotIdentityReader distinguishes backend lifetimes and query-only overlays.
type ContextSnapshotIdentityReader interface {
	SnapshotIdentityContext(context.Context) (string, error)
}

// CurrentSnapshotIdentity returns the backend's complete key, falling back to the analysis revision for custom readers.
func CurrentSnapshotIdentity(ctx context.Context, reader ContextProjectionRevisionReader) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if reader, ok := reader.(ContextSnapshotIdentityReader); ok {
		return reader.SnapshotIdentityContext(ctx)
	}
	revision, err := CurrentAnalysisRevision(ctx, reader)
	if err != nil {
		return "", err
	}
	return revision.CacheKey(), nil
}
