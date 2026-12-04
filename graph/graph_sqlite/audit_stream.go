package graph_sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// StreamAuditSnapshotContext streams complete rows within one existing SQLite read-session lifetime.
func (s *Store) StreamAuditSnapshotContext(ctx context.Context, node func(*basetypes.Node) error, edge func(*basetypes.Edge) error) error {
	return s.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		return reader.(*readSessionReader).StreamAuditSnapshotContext(ctx, node, edge)
	})
}

// StreamAuditSnapshotContext reuses the bound transaction without opening a nested read session.
func (r *readSessionReader) StreamAuditSnapshotContext(ctx context.Context, node func(*basetypes.Node) error, edge func(*basetypes.Edge) error) error {
	ctx, err := r.bind(ctx)
	if err != nil {
		return err
	}
	if node == nil || edge == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	var diagnostics nodeDiagnosticReadCache
	if err := streamAuditRows(ctx, r.tx, `SELECT `+lookupNodeCols+` FROM nodes`, func(rows *sql.Rows) (*basetypes.Node, error) {
		return scanNodeWithDiagnosticCache(rows, &diagnostics)
	}, node); err != nil {
		return err
	}
	return streamAuditRows(ctx, r.tx, `SELECT `+lookupEdgeCols+` FROM edges`, func(rows *sql.Rows) (*basetypes.Edge, error) { return scanEdge(rows) }, edge)
}

// StreamAuditProjectionContext strictly scans full rows while reusing narrow audit records.
func (s *Store) StreamAuditProjectionContext(ctx context.Context, node func(*basetypes.Node) error, edge func(*basetypes.Edge) error) error {
	return s.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		return reader.(*readSessionReader).StreamAuditProjectionContext(ctx, node, edge)
	})
}

// StreamAuditProjectionContext reuses the bound transaction and synchronous row buffers.
func (r *readSessionReader) StreamAuditProjectionContext(ctx context.Context, node func(*basetypes.Node) error, edge func(*basetypes.Edge) error) error {
	ctx, err := r.bind(ctx)
	if err != nil {
		return err
	}
	if node == nil || edge == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	var diagnostics nodeDiagnosticReadCache
	if err := streamAuditProjectionRows(ctx, r.tx, `SELECT `+lookupNodeCols+` FROM nodes`, scanAuditNodeWithDiagnosticCache(&diagnostics), node); err != nil {
		return err
	}
	return streamAuditProjectionRows(ctx, r.tx, `SELECT `+lookupEdgeCols+` FROM edges`, scanAuditEdge, edge)
}

// StreamResolutionReportEdgesContext streams validated report edge projections in one read session.
func (s *Store) StreamResolutionReportEdgesContext(ctx context.Context, visit func(*basetypes.Edge) error) error {
	return s.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		return reader.(*readSessionReader).StreamResolutionReportEdgesContext(ctx, visit)
	})
}

// StreamResolutionReportEdgesContext reuses the active read transaction when a session is already bound.
func (r *readSessionReader) StreamResolutionReportEdgesContext(ctx context.Context, visit func(*basetypes.Edge) error) error {
	ctx, err := r.bind(ctx)
	if err != nil {
		return err
	}
	if visit == nil {
		return graph_store.ErrContextReaderUnavailable
	}
	// Read every full row so excluded report kinds still receive the same strict persisted-field validation.
	return streamAuditProjectionRows(ctx, r.tx, `SELECT `+lookupEdgeCols+` FROM edges`, scanAuditEdge, visit)
}

// streamAuditRows decodes one complete row at a time and preserves scan, callback and close failures.
func streamAuditRows[T any](ctx context.Context, queryer readQueryer, query string, scan func(*sql.Rows) (*T, error), visit func(*T) error) (err error) {
	rows, err := queryer.QueryContext(ctx, query)
	if err != nil {
		return backendErr("audit_stream_query", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		row, err := scan(rows)
		if err != nil {
			return backendErr("audit_stream_scan", err)
		}
		if err := visit(row); err != nil {
			return err
		}
	}
	return backendErr("audit_stream_rows", rows.Err())
}

func streamAuditProjectionRows[T any](ctx context.Context, queryer readQueryer, query string, scan func(*sql.Rows, *T) error, visit func(*T) error) (err error) {
	rows, err := queryer.QueryContext(ctx, query)
	if err != nil {
		return backendErr("audit_stream_query", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	var row T
	var zero T
	for rows.Next() {
		row = zero
		if err := scan(rows, &row); err != nil {
			return backendErr("audit_stream_scan", err)
		}
		if err := visit(&row); err != nil {
			return err
		}
	}
	return backendErr("audit_stream_rows", rows.Err())
}

var _ graph_store.ContextAuditSnapshotStreamer = (*Store)(nil)
var _ graph_store.ContextAuditSnapshotStreamer = (*readSessionReader)(nil)
var _ graph_store.ContextAuditProjectionStreamer = (*Store)(nil)
var _ graph_store.ContextAuditProjectionStreamer = (*readSessionReader)(nil)
var _ graph_store.ContextEdgeProjectionStreamer = (*Store)(nil)
var _ graph_store.ContextEdgeProjectionStreamer = (*readSessionReader)(nil)
