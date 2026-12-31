package graph_store

import (
	"context"
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// ContextAuditSnapshotStreamer visits all nodes before all edges from one consistent read snapshot.
// Callbacks are synchronous and must not mutate the backend or retain its mutable row buffers.
type ContextAuditSnapshotStreamer interface {
	StreamAuditSnapshotContext(context.Context, func(*basetypes.Node) error, func(*basetypes.Edge) error) error
}

// ContextAuditProjectionStreamer streams strictly validated rows as the fields needed by graph auditing.
// Backends validate every persisted field; callbacks are synchronous and must not retain row buffers.
type ContextAuditProjectionStreamer interface {
	StreamAuditProjectionContext(context.Context, func(*basetypes.Node) error, func(*basetypes.Edge) error) error
}

// ContextEdgeProjectionStreamer validates and visits every persisted edge in one read session.
// Callbacks are synchronous and must not retain the projected row.
type ContextEdgeProjectionStreamer interface {
	StreamResolutionReportEdgesContext(context.Context, func(*basetypes.Edge) error) error
}

// auditStreamContext retains endpoint identities and binding ownership without retaining full graph metadata.
func auditStreamContext(ctx context.Context, reader ContextAuditSnapshotStreamer) error {
	return auditGraphStream(ctx, reader.StreamAuditSnapshotContext)
}

func auditProjectionContext(ctx context.Context, reader ContextAuditProjectionStreamer) error {
	return auditGraphStream(ctx, reader.StreamAuditProjectionContext)
}

type auditSnapshotStream func(context.Context, func(*basetypes.Node) error, func(*basetypes.Edge) error) error

func auditGraphStream(ctx context.Context, stream auditSnapshotStream) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	nodes := make(map[string]*basetypes.Node)
	var ownership []bindingOwnershipRecord
	var endpoints *scopedEdgeEndpointValidator
	index := 0
	err := stream(ctx, func(node *basetypes.Node) error {
		defer func() { index++ }()
		if node == nil {
			return nil
		}
		if err := ValidatePersistedNode(node); err != nil {
			return fmt.Errorf("node %d: %w", index, err)
		}
		nodes[node.ID] = &basetypes.Node{ID: node.ID, Kind: node.Kind, Name: node.Name, FilePath: node.FilePath, ScopeID: node.ScopeID}
		if endpoints == nil {
			endpoints = newScopedEdgeEndpointValidator(nodes)
		}
		return ctx.Err()
	}, func(edge *basetypes.Edge) error {
		if endpoints == nil {
			endpoints = newScopedEdgeEndpointValidator(nodes)
		}
		if err := endpoints.validate(edge); err != nil {
			return err
		}
		if edge != nil && (edge.Kind == basetypes.EdgeMemberOf || edge.Kind == basetypes.EdgeParamOf) {
			ownership = append(ownership, bindingOwnershipRecord{
				from: edge.From, to: edge.To, kind: edge.Kind,
				sourceFile: edge.SourceFile, line: edge.Line, sourceCol: edge.SourceCol,
			})
		}
		return ctx.Err()
	})
	if err != nil {
		return fmt.Errorf("graph audit: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateBindingOwnershipRecords(nodes, ownership); err != nil {
		return fmt.Errorf("graph audit: %w", err)
	}
	return nil
}
