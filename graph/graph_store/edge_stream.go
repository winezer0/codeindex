package graph_store

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// ContextEdgeSnapshotStreamer visits complete decoded edges from one read snapshot.
// Callbacks are synchronous and must not mutate the backend or retain mutable row buffers.
type ContextEdgeSnapshotStreamer interface {
	StreamEdgeSnapshotContext(context.Context, func(*basetypes.Edge) error) error
}

// VisitAllEdgesStrict preserves decoding, provenance, cancellation and visitor errors.
// Visitors can observe rows before a later error and must discard partial aggregates on failure.
func VisitAllEdgesStrict(ctx context.Context, reader ContextSnapshotReader, visit func(*basetypes.Edge) error) error {
	if ctx == nil {
		return ErrNilContext
	}
	if reader == nil || visit == nil {
		return ErrContextReaderUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var originErr error
	checked := func(edge *basetypes.Edge) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if originErr == nil {
			originErr = ValidateEdgeOrigins([]*basetypes.Edge{edge})
		}
		if originErr != nil {
			// Finish decoding so backend corruption retains precedence over provenance errors.
			return nil
		}
		return visit(edge)
	}
	if streaming, ok := reader.(ContextEdgeSnapshotStreamer); ok {
		if err := streaming.StreamEdgeSnapshotContext(ctx, checked); err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return originErr
	}
	edges, err := reader.AllEdgesContext(ctx)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if err := checked(edge); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return originErr
}
