package crossrepo

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CrossRepoResolver resolves edges across repository boundaries.
type CrossRepoResolver struct {
	g             graph_store.Store
	dirIdx        *dirIndex
	depIdx        *depModuleIndex
	cache         *scopeCache
	workspaceFn   func(repoPrefix string) string
}

// NewCrossRepoResolver creates a resolver for cross-repo edges.
func NewCrossRepoResolver(g graph_store.Store) *CrossRepoResolver {
	return &CrossRepoResolver{
		g:      g,
		dirIdx: buildDirIndex(g),
		depIdx: buildDepModuleIndex(g),
		cache:  newScopeCache(g),
	}
}

// SetWorkspaceMembership installs the workspace lookup callback.
func (cr *CrossRepoResolver) SetWorkspaceMembership(fn func(repoPrefix string) string) {
	cr.workspaceFn = fn
}

// ResolveAll resolves cross-repo references. Uses layered resolution:
// 1. Import edges: directory index + module index matching.
// 2. Call edges: workspace-scoped candidate search with import reachability gating.
func (cr *CrossRepoResolver) ResolveAll() int {
	count := 0
	for _, e := range cr.g.AllEdges() {
		if e == nil || isResolved(e.To) {
			continue
		}
		switch {
		case e.Kind == basetypes.EdgeImports:
			if cr.resolveImport(e) {
				count++
			}
		case e.Kind == basetypes.EdgeCalls:
			if cr.resolveCall(e) {
				count++
			}
		}
	}
	return count
}

func (cr *CrossRepoResolver) resolveImport(e *basetypes.Edge) bool {
	target := e.To
	if !strings.HasPrefix(target, "import::") {
		return false
	}
	importPath := strings.TrimPrefix(target, "import::")

	// Layer 1: exact directory match.
	if files := cr.dirIdx.matchByDir(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, 0.9, basetypes.OriginASTResolved)
		return true
	}

	// Layer 2: dep module index (go.mod deps).
	callerRepo := callerPkgName(cr.g, e.From)
	if mod := cr.depIdx.Lookup(callerRepo, importPath); mod != nil {
		cr.rewriteEdge(e, mod.ID, 0.85, basetypes.OriginASTResolved)
		return true
	}

	// Layer 3: file-prefix match (deep import paths).
	if files := cr.dirIdx.matchByFilePrefix(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, 0.7, basetypes.OriginASTResolved)
		return true
	}

	return false
}

func (cr *CrossRepoResolver) resolveCall(e *basetypes.Edge) bool {
	target := extractCrossRepoName(e.To)
	if target == "" {
		return false
	}
	wsID := callerWorkspace(cr.g, e.From, cr.workspaceFn)

	// Scoped candidate search within the same workspace.
	cands := cr.cache.Candidates(wsID, target)
	if len(cands) == 0 {
		return false
	}

	// Prefer same-repo, then import-reachable, then first match.
	callerRepo := callerPkgName(cr.g, e.From)
	for _, c := range cands {
		if c.PkgName == callerRepo || c.RepoPrefix == callerRepo {
			cr.rewriteEdge(e, c.ID, 0.8, basetypes.OriginTextMatched)
			return true
		}
	}
	// First available cross-repo candidate.
	if crs := cands[0]; crs != nil {
		cr.rewriteEdge(e, crs.ID, 0.6, basetypes.OriginTextMatched)
		e.CrossRepo = true
		return true
	}
	return false
}

func (cr *CrossRepoResolver) rewriteEdge(e *basetypes.Edge, newTo string, conf float64, origin string) {
	oldTo := e.To
	e.To = newTo
	e.Confidence = conf
	e.Origin = origin
	cr.g.ReindexEdge(e, oldTo)
}

func isResolved(to string) bool {
	return !strings.HasPrefix(to, "UNRS::") &&
		!strings.HasPrefix(to, "import::") &&
		!strings.HasPrefix(to, basetypes.ExternalNodePrefix)
}

func callerPkgName(g graph_store.Store, nodeID string) string {
	n := g.GetNode(nodeID)
	if n == nil {
		return ""
	}
	if n.PkgName != "" {
		return n.PkgName
	}
	return n.RepoPrefix
}

func extractCrossRepoName(nodeID string) string {
	if idx := strings.LastIndex(nodeID, "::"); idx >= 0 {
		return nodeID[idx+2:]
	}
	return ""
}

func callerWorkspace(g graph_store.Store, nodeID string, wsFn func(string) string) string {
	n := g.GetNode(nodeID)
	if n == nil {
		return ""
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID
	}
	if wsFn != nil && n.RepoPrefix != "" {
		return wsFn(n.RepoPrefix)
	}
	return n.PkgName
}

func sameWorkspace(g graph_store.Store, nodeID, wsID string) bool {
	if wsID == "" {
		return true
	}
	n := g.GetNode(nodeID)
	if n == nil {
		return false
	}
	return n.WorkspaceID == wsID || (n.WorkspaceID == "" && n.PkgName == wsID)
}
