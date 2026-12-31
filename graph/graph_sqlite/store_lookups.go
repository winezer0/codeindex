package graph_sqlite

import "strings"

// storedNodeCols defines the physical node write order, including its diagnostic reference.
const storedNodeCols = `id, kind, name, qual_name, file_path, start_line, start_col, end_line, end_col, language, module_class, resolution_state, declaration_origin, call_boundary_kind, repo_prefix, pkg_name, unit_id, unit_kind, workspace_id, project_id, scope_id, type_name, ecosys, version, system_layer, arg_count, signature, visibility, doc, meta, access_scopes_json, access_scope_state, diagnostic_digest`

// lookupNodeCols adds the scoped payload to the physical columns in scanNode order.
// The correlated lookup stays in the same statement/read snapshot and avoids N+1 reads.
const lookupNodeCols = storedNodeCols + `, (SELECT payload FROM node_diagnostic_sets WHERE scope_id=nodes.scope_id AND digest=nodes.diagnostic_digest)`
const lookupEdgeCols = `from_id, to_id, kind, target_module_class, resolution_state, target_relation, resolution_evidence, call_boundary_kind, file_path, line, source_col, origin, cross_repo, vias, alias, arg_count, meta, unresolved_target`

// dedupeNonEmpty drops empties and duplicates, preserving first-seen order.
func dedupeNonEmpty(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// inPlaceholders returns "?,?,?" for n bound parameters.
func inPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(",?", n)[1:]
}

// toAnyArgs widens a string slice for variadic Query/Exec args.
func toAnyArgs(ss []string) []any {
	args := make([]any, len(ss))
	for i, v := range ss {
		args[i] = v
	}
	return args
}

// escapeLikePattern escapes the LIKE metacharacters so the substring matches
// literally under `... LIKE ? ESCAPE '\\'`.
func escapeLikePattern(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
