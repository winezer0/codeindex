package graph_sqlite

import (
	"context"
	"database/sql"

	"github.com/winezer0/parser/basetypes"
)

const (
	catalogIdentityCols          = `id, kind, name, qual_name, file_path, start_line, start_col, end_line, end_col, language, module_class, resolution_state, declaration_origin, call_boundary_kind, repo_prefix, pkg_name, unit_id, unit_kind, workspace_id, project_id, scope_id, type_name, ecosys`
	catalogIdentityReadOperation = "query_node_identities"
	catalogIdentityScanOperation = "query_node_identities_scan"
	catalogIdentityRowsOperation = "query_node_identities_rows"
)

// queryCatalogIdentities avoids fetching diagnostic payloads for unrelated endpoint identities.
func queryCatalogIdentities(ctx context.Context, reader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]*basetypes.Node, error) {
	rows, err := reader.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, backendErr(catalogIdentityReadOperation, err)
	}
	defer rows.Close()
	var nodes []*basetypes.Node
	for rows.Next() {
		var node basetypes.Node
		err := rows.Scan(catalogIdentityDestinations(&node)...)
		if err != nil {
			return nil, backendErr(catalogIdentityScanOperation, err)
		}
		nodes = append(nodes, &node)
	}
	return nodes, backendErr(catalogIdentityRowsOperation, rows.Err())
}

// catalogIdentityDestinations keeps compact projection column order authoritative in one place.
func catalogIdentityDestinations(node *basetypes.Node) []any {
	return []any{&node.ID, &node.Kind, &node.Name, &node.QualName, &node.FilePath,
		&node.StartLine, &node.StartCol, &node.EndLine, &node.EndCol, &node.Language,
		&node.ModuleClass, &node.ResolutionState, &node.DeclarationOrigin, &node.CallBoundaryKind,
		&node.RepoPrefix, &node.PkgName, &node.UnitID, &node.UnitKind,
		&node.WorkspaceID, &node.ProjectID, &node.ScopeID, &node.TypeName, &node.Ecosys}
}
