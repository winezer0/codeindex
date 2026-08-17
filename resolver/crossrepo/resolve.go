package crossrepo

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	resolverconfidence "github.com/winezer0/codeindex/resolver/confidence"
	"github.com/winezer0/parser/basetypes"
)

type CrossRepoResolver struct {
	g           graph_store.Store
	dirIdx      *dirIndex
	depIdx      *depModuleIndex
	cache       *scopeCache
	workspaceFn func(repoPrefix string) string
}

func NewCrossRepoResolver(g graph_store.Store) *CrossRepoResolver {
	return &CrossRepoResolver{
		g:      g,
		dirIdx: buildDirIndex(g),
		depIdx: buildDepModuleIndex(g),
		cache:  newScopeCache(g),
	}
}

func (cr *CrossRepoResolver) SetWorkspaceMembership(fn func(repoPrefix string) string) {
	cr.workspaceFn = fn
}

func (cr *CrossRepoResolver) ResolveAll() int {
	count := 0
	for _, e := range graph_store.ReadAllEdges(context.Background(), cr.g) {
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
	importPath, ok := parseImportTarget(e.To)
	if !ok {
		return false
	}
	if files := cr.dirIdx.matchByDir(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, resolverconfidence.ReceiverType, basetypes.OriginASTResolved)
		return true
	}
	callerRepo := callerPkgName(cr.g, e.From)
	if mod := cr.depIdx.Lookup(callerRepo, importPath); mod != nil {
		cr.rewriteEdge(e, mod.ID, resolverconfidence.ReachableImport, basetypes.OriginASTResolved)
		return true
	}
	if files := cr.dirIdx.matchByFilePrefix(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, resolverconfidence.RepositoryFallback, basetypes.OriginASTResolved)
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
	cands := cr.cache.Candidates(wsID, target)
	if len(cands) == 0 {
		return false
	}
	callerRepo := callerPkgName(cr.g, e.From)
	for _, c := range cands {
		if c.PkgName == callerRepo || c.RepoPrefix == callerRepo {
			cr.rewriteEdge(e, c.ID, resolverconfidence.ReachableImport, basetypes.OriginTextMatched)
			annotateCandidateMeta(e, cands, "crossrepo_call_repo_fallback")
			return true
		}
	}
	if wsID != "" {
		for _, c := range cands {
			if sameWorkspace(cr.g, c.ID, wsID) {
				cr.rewriteEdge(e, c.ID, resolverconfidence.WorkspaceMatch, basetypes.OriginTextMatched)
				e.CrossRepo = true
				annotateCandidateMeta(e, cands, "crossrepo_call_workspace")
				return true
			}
		}
		return false
	}
	if crs := cands[0]; crs != nil {
		cr.rewriteEdge(e, crs.ID, resolverconfidence.WorkspaceMatch, basetypes.OriginTextMatched)
		e.CrossRepo = true
		annotateCandidateMeta(e, cands, "crossrepo_call_fallback")
		return true
	}
	return false
}

func (cr *CrossRepoResolver) rewriteEdge(e *basetypes.Edge, newTo string, conf float64, origin string) {
	if !graph_store.RewriteEdgeTarget(cr.g, e, newTo) {
		return
	}
	e.Confidence = conf
	e.Origin = origin
}

func isResolved(to string) bool {
	if strings.Contains(to, basetypes.UnresolvedNodePrefix) {
		return false
	}
	return !strings.HasPrefix(to, "UNRS::") &&
		!isCanonicalUnresolvedTarget(to)
}

func callerPkgName(g graph_store.Store, nodeID string) string {
	n := graph_store.ReadNode(context.Background(), g, nodeID)
	if n == nil {
		return ""
	}
	if n.PkgName != "" {
		return n.PkgName
	}
	return n.RepoPrefix
}

func extractCrossRepoName(nodeID string) string {
	toNode := basetypes.ParseToNode(nodeID)
	if idx := strings.Index(nodeID, basetypes.UnresolvedNodePrefix); idx > 0 {
		return extractCrossRepoName(nodeID[idx:])
	}
	if !toNode.IsResolved {
		return toNodeSymbolName(toNode)
	}
	if idx := strings.LastIndex(nodeID, "::"); idx >= 0 {
		return nodeID[idx+2:]
	}
	return ""
}

func callerWorkspace(g graph_store.Store, nodeID string, wsFn func(string) string) string {
	n := graph_store.ReadNode(context.Background(), g, nodeID)
	if n == nil {
		return ""
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID
	}
	if wsFn != nil && n.RepoPrefix != "" {
		return wsFn(n.RepoPrefix)
	}
	return ""
}

func sameWorkspace(g graph_store.Store, nodeID, wsID string) bool {
	if wsID == "" {
		return true
	}
	n := graph_store.ReadNode(context.Background(), g, nodeID)
	if n == nil {
		return false
	}
	return n.WorkspaceID == wsID || (n.WorkspaceID == "" && n.PkgName == wsID)
}
