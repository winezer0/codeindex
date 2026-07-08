package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/parser/basetypes"
)

// candidateWorkspaceID extracts the same slug from a candidate node.
func candidateWorkspaceID(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID
	}
	return n.RepoPrefix
}

// crossWorkspaceEligible reports whether sourceWS is permitted to
// reach a candidate in targetWS, optionally constrained by the
// candidate's import path. importPath == "" means "any module"
// (function/method calls — they don't carry an import path so the
// only check is workspace-pair declaration).
func (cr *CrossRepoResolver) crossWorkspaceEligible(sourceWS, targetWS, importPath string) bool {
	if sourceWS == targetWS {
		return true
	}
	if cr.crossWorkspaceLookup == nil {
		// Legacy / unwired callers: no boundary enforcement.
		return true
	}
	rules := cr.crossWorkspaceLookup(sourceWS)
	for _, rule := range rules {
		if rule.Workspace != targetWS {
			continue
		}
		if importPath == "" {
			// Function/method call into a declared cross-workspace
			// dep is allowed once the workspace pair is declared —
			// iteration 1 doesn't try to require an import-path
			// match for non-import edges.
			return true
		}
		for _, m := range rule.Modules {
			if m == importPath || strings.HasPrefix(importPath, m+"/") {
				return true
			}
		}
	}
	return false
}

// pickImportCandidate chooses the best cross-repo file candidate for an
// import: a candidate in the importer's own workspace wins outright;
// otherwise the first candidate the cross-workspace policy permits is
// used. Returns nil when no candidate clears the boundary, so the caller
// falls through to its dep-module / external handling.
//
// This replaces the old "first dir match, then a single boundary check
// that bailed to external" rule, which mis-resolved when two same-named
// modules live in different workspaces — the worktree-instance case,
// where the importer's workspace has its own copy of the imported module
// but the canonical copy (in another workspace) sorted first.
func (cr *CrossRepoResolver) pickImportCandidate(callerWS, importPath string, candidates []*basetypes.Node) *basetypes.Node {
	for _, c := range candidates {
		if candidateWorkspaceID(c) == callerWS {
			return c
		}
	}
	for _, c := range candidates {
		if cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), importPath) {
			return c
		}
	}
	return nil
}

// pickQualNameCandidate enumerates every node that shares qualName and
// returns the one in the caller's own workspace, else the first the
// cross-workspace policy permits, else nil. The graph's qual-name index
// is single-valued, so when the same module is checked out twice (a
// canonical checkout plus a worktree instance under its own prefix) only
// one node is reachable by qual name; the two share a Name, so the
// multi-valued by-name index recovers the full candidate set. `single`
// is the node the single-valued lookup already returned — used to learn
// the shared Name without a second qual-name probe.
func (cr *CrossRepoResolver) pickQualNameCandidate(callerWS, qualName string, single *basetypes.Node) *basetypes.Node {
	if single == nil || single.Name == "" {
		return nil
	}
	all := cr.graph.FindNodesByNames([]string{single.Name})[single.Name]
	var cands []*basetypes.Node
	for _, c := range all {
		if c != nil && c.QualName == qualName {
			cands = append(cands, c)
		}
	}
	for _, c := range cands {
		if candidateWorkspaceID(c) == callerWS {
			return c
		}
	}
	for _, c := range cands {
		if cr.crossWorkspaceEligible(callerWS, candidateWorkspaceID(c), qualName) {
			return c
		}
	}
	return nil
}
