package graph_sqlite

import (
	"context"
	"database/sql"

	"github.com/winezer0/parser/basetypes"
)

type dispatchQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

const (
	dispatchNodesOperation = "method_dispatch_nodes"
	dispatchEdgesOperation = "method_dispatch_edges"
	dispatchNodeColumns    = `id, kind, name, language, repo_prefix, pkg_name, workspace_id, project_id, scope_id, type_name`
)

// readMethodDispatchNodes reads only identity, arity and parameter facts consumed by dispatch matching.
// Full node/evidence reads retain their metadata, access facts and Value Flow diagnostics.
func readMethodDispatchNodes(ctx context.Context, reader dispatchQueryer) ([]*basetypes.Node, error) {
	// Parameter metadata is consumed only by Java dispatch signature matching.
	// The uncorrelated existence test runs once; all identity rows remain present.
	rows, err := reader.QueryContext(ctx, `SELECT `+dispatchNodeColumns+`, arg_count, CASE WHEN kind=? AND EXISTS(SELECT 1 FROM nodes m WHERE m.kind=? AND m.language=?) THEN meta ELSE NULL END FROM nodes WHERE kind IN (?, ?, ?, ?, ?)`,
		string(basetypes.KindParam), string(basetypes.KindMethod), basetypes.LanguageJava, string(basetypes.KindMethod), string(basetypes.KindType), string(basetypes.KindInterface), string(basetypes.KindParam), string(basetypes.KindGenericParam))
	if err != nil {
		return nil, backendErr(dispatchNodesOperation, err)
	}
	defer rows.Close()
	var nodes []*basetypes.Node
	for rows.Next() {
		node, err := scanMethodDispatchNode(rows)
		if err != nil {
			return nil, backendErr(dispatchNodesOperation, err)
		}
		nodes = append(nodes, node)
	}
	return nodes, backendErr(dispatchNodesOperation, rows.Err())
}

// scanMethodDispatchNode preserves unknown and exact Java parameter metadata without decoding unrelated facts.
func scanMethodDispatchNode(row interface{ Scan(...any) error }) (*basetypes.Node, error) {
	var node basetypes.Node
	var arity sql.NullString
	var meta []byte
	if err := row.Scan(&node.ID, &node.Kind, &node.Name, &node.Language, &node.RepoPrefix,
		&node.PkgName, &node.WorkspaceID, &node.ProjectID, &node.ScopeID, &node.TypeName, &arity, &meta); err != nil {
		return nil, err
	}
	if arity.Valid && arity.String != "" {
		value, err := basetypes.ParseArityRange(arity.String)
		if err != nil {
			return nil, err
		}
		node.ArgCount = &value
	}
	if len(meta) > 0 {
		value, err := decodeMeta(meta)
		if err != nil {
			return nil, err
		}
		node.Meta = value
	}
	return &node, nil
}

// readMethodDispatchEdges avoids decoding edge provenance that is not a dispatch relation input.
// Queries materialize evidence through the original complete edge readers, never these compact inputs.
func readMethodDispatchEdges(ctx context.Context, reader dispatchQueryer) ([]*basetypes.Edge, error) {
	rows, err := reader.QueryContext(ctx, `SELECT from_id, to_id, kind FROM edges WHERE kind IN (?, ?, ?, ?)`,
		string(basetypes.EdgeMemberOf), string(basetypes.EdgeImplements), string(basetypes.EdgeExtends), string(basetypes.EdgeParamOf))
	if err != nil {
		return nil, backendErr(dispatchEdgesOperation, err)
	}
	defer rows.Close()
	var edges []*basetypes.Edge
	for rows.Next() {
		var edge basetypes.Edge
		if err := rows.Scan(&edge.From, &edge.To, &edge.Kind); err != nil {
			return nil, backendErr(dispatchEdgesOperation, err)
		}
		edges = append(edges, &edge)
	}
	return edges, backendErr(dispatchEdgesOperation, rows.Err())
}
