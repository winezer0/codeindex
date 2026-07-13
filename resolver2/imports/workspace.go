package imports

import "github.com/winezer0/parser/basetypes"

// WorkspaceMembership maps a graph file path to the package-manager
// workspace that owns it. A monorepo is typically a package-manager
// workspace — a root manifest (npm/yarn package.json,
// pnpm-workspace.yaml, Cargo.toml) declares a set of member packages.
// Two member packages may legitimately define symbols or packages with
// the same name; when import resolution finds several identically-named
// candidates, the resolver prefers the one that sits in the importing
// file's own workspace.
//
// Given a repo-prefixed graph file path, an implementation returns an
// opaque workspace identifier — any stable string that is equal for two
// files in the same workspace and differs across workspaces. Returns ""
// when the file belongs to no detected workspace (plain repo, or a file
// outside every member directory); callers treat "" as "no workspace
// signal" and fall back to the existing tie-break logic.
type WorkspaceMembership func(filePath string) string

// PickSameWorkspaceFile picks, from a set of equally-ranked file
// candidates, the one that shares the importing file's package-manager
// workspace. It returns that candidate, or nil when no workspace lookup
// is installed, the importer belongs to no workspace, or zero / more
// than one candidate matches the importer's workspace (an ambiguous or
// empty result is left to the caller's existing tie-break).
//
// This is the same-workspace-preference rule for a name collision:
// when an import of a bare name (`logger`) matches a directory in two
// different workspace members, the member that belongs to the
// importer's own workspace wins.
func PickSameWorkspaceFile(fn WorkspaceMembership, callerFile string, candidates []*basetypes.Node) *basetypes.Node {
	if fn == nil || callerFile == "" || len(candidates) < 2 {
		return nil
	}
	callerWS := fn(callerFile)
	if callerWS == "" {
		return nil
	}
	var match *basetypes.Node
	for _, n := range candidates {
		if n == nil || n.Kind != basetypes.KindFile {
			continue
		}
		if fn(n.FilePath) != callerWS {
			continue
		}
		if match != nil {
			// More than one candidate sits in the importer's
			// workspace — the workspace does not disambiguate, so
			// defer to the caller's existing tie-break.
			return nil
		}
		match = n
	}
	return match
}
