package graph_store

import (
	"context"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// AuditGraphContext reads and validates the complete graph snapshot at a
// phase boundary. It is intentionally separate from individual mutations so
// late resolver rewrites are checked as well.
func AuditGraphContext(ctx context.Context, reader ContextGraphReader) error {
	if ctx == nil {
		return ErrNilContext
	}
	if reader == nil {
		return ErrContextReaderUnavailable
	}
	if projection, ok := reader.(ContextAuditProjectionStreamer); ok {
		return auditProjectionContext(ctx, projection)
	}
	if streaming, ok := reader.(ContextAuditSnapshotStreamer); ok {
		return auditStreamContext(ctx, streaming)
	}
	nodes, err := ReadAllNodesStrict(ctx, reader)
	if err != nil {
		return fmt.Errorf("graph audit nodes: %w", err)
	}
	edges, err := ReadAllEdgesStrict(ctx, reader)
	if err != nil {
		return fmt.Errorf("graph audit edges: %w", err)
	}
	if err := ValidateFinalGraphSnapshot(nodes, edges); err != nil {
		return fmt.Errorf("graph audit: %w", err)
	}
	return nil
}

// IsFinalPersistedEndpoint reports whether an ID is valid at a graph phase
// boundary. It is exported for indexer diagnostics and tests.
func IsFinalPersistedEndpoint(id string, unresolvedTarget bool) bool {
	if _, err := basetypes.ParseNativeID(id); err == nil {
		return true
	}
	if basetypes.IsResolvedTarget(id) {
		return true
	}
	return unresolvedTarget && basetypes.IsCanonicalUnresolvedTarget(id)
}
