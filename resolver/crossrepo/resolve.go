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
	ctx         context.Context
}

func NewCrossRepoResolver(g graph_store.Store) (*CrossRepoResolver, error) {
	ctx := context.Background()
	return NewCrossRepoResolverWithContext(ctx, g)
}

// NewCrossRepoResolverWithContext creates a resolver whose index construction
// observes the caller's cancellation context.
func NewCrossRepoResolverWithContext(ctx context.Context, g graph_store.Store) (*CrossRepoResolver, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	dirIdx, err := buildDirIndex(ctx, g)
	if err != nil {
		return nil, err
	}
	depIdx, err := buildDepModuleIndex(ctx, g)
	if err != nil {
		return nil, err
	}
	return &CrossRepoResolver{
		g:      g,
		ctx:    ctx,
		dirIdx: dirIdx,
		depIdx: depIdx,
		cache:  newScopeCache(g),
	}, nil
}

// SetContext installs the cancellation context for this resolution pass.
func (cr *CrossRepoResolver) SetContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cr.ctx = ctx
	dirIdx, err := buildDirIndex(ctx, cr.g)
	if err != nil {
		return err
	}
	depIdx, err := buildDepModuleIndex(ctx, cr.g)
	if err != nil {
		return err
	}
	cr.dirIdx = dirIdx
	cr.depIdx = depIdx
	return nil
}

func (cr *CrossRepoResolver) SetWorkspaceMembership(fn func(repoPrefix string) string) {
	cr.workspaceFn = fn
}

func (cr *CrossRepoResolver) ResolveAll() (int, error) {
	count := 0
	edges, err := graph_store.ReadAllEdgesStrict(cr.ctx, cr.g)
	if err != nil {
		return 0, err
	}
	for _, e := range edges {
		if err := cr.ctx.Err(); err != nil {
			return count, cr.ctx.Err()
		}
		if e == nil || isResolved(e.To) {
			continue
		}
		switch {
		case e.Kind == basetypes.EdgeImports:
			resolved, err := cr.resolveImport(e)
			if err != nil {
				return count, err
			}
			if resolved {
				count++
			}
		case e.Kind == basetypes.EdgeCalls:
			resolved, err := cr.resolveCall(e)
			if err != nil {
				return count, err
			}
			if resolved {
				count++
			}
		}
	}
	return count, nil
}

func (cr *CrossRepoResolver) resolveImport(e *basetypes.Edge) (bool, error) {
	importPath, ok := parseImportTarget(e.To)
	if !ok {
		return false, nil
	}
	if files := cr.dirIdx.matchByDir(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, resolverconfidence.ReceiverType, basetypes.OriginASTResolved)
		return true, nil
	}
	callerRepo, err := callerPkgName(cr.ctx, cr.g, e.From)
	if err != nil {
		return false, err
	}
	if mod := cr.depIdx.Lookup(callerRepo, importPath); mod != nil {
		cr.rewriteEdge(e, mod.ID, resolverconfidence.ReachableImport, basetypes.OriginASTResolved)
		return true, nil
	}
	if files := cr.dirIdx.matchByFilePrefix(importPath); len(files) > 0 {
		cr.rewriteEdge(e, files[0].ID, resolverconfidence.RepositoryFallback, basetypes.OriginASTResolved)
		return true, nil
	}
	return false, nil
}
func (cr *CrossRepoResolver) resolveCall(e *basetypes.Edge) (bool, error) {
	target := extractCrossRepoName(e.To)
	if target == "" {
		return false, nil
	}
	wsID, err := callerWorkspace(cr.ctx, cr.g, e.From, cr.workspaceFn)
	if err != nil {
		return false, err
	}
	cands, err := cr.cache.Candidates(cr.ctx, wsID, target)
	if err != nil {
		return false, err
	}
	if len(cands) == 0 {
		return false, nil
	}
	callerRepo, err := callerPkgName(cr.ctx, cr.g, e.From)
	if err != nil {
		return false, err
	}
	for _, c := range cands {
		if c.PkgName == callerRepo || c.RepoPrefix == callerRepo {
			cr.rewriteEdge(e, c.ID, resolverconfidence.ReachableImport, basetypes.OriginTextMatched)
			annotateCandidateMeta(e, cands, "crossrepo_call_repo_fallback")
			return true, nil
		}
	}
	if wsID != "" {
		for _, c := range cands {
			same, err := sameWorkspace(cr.ctx, cr.g, c.ID, wsID)
			if err != nil {
				return false, err
			}
			if same {
				cr.rewriteEdge(e, c.ID, resolverconfidence.WorkspaceMatch, basetypes.OriginTextMatched)
				e.CrossRepo = true
				annotateCandidateMeta(e, cands, "crossrepo_call_workspace")
				return true, nil
			}
		}
		return false, nil
	}
	if crs := cands[0]; crs != nil {
		cr.rewriteEdge(e, crs.ID, resolverconfidence.WorkspaceMatch, basetypes.OriginTextMatched)
		e.CrossRepo = true
		annotateCandidateMeta(e, cands, "crossrepo_call_fallback")
		return true, nil
	}
	return false, nil
}

func (cr *CrossRepoResolver) rewriteEdge(e *basetypes.Edge, newTo string, conf float64, origin string) {
	changed, err := graph_store.RewriteEdgeTarget(cr.ctx, cr.g, e, newTo)
	if err != nil || !changed {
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

func callerPkgName(ctx context.Context, g graph_store.Store, nodeID string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if n == nil {
		return "", nil
	}
	if n.PkgName != "" {
		return n.PkgName, nil
	}
	return n.RepoPrefix, nil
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

func callerWorkspace(ctx context.Context, g graph_store.Store, nodeID string, wsFn func(string) string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if n == nil {
		return "", nil
	}
	if n.WorkspaceID != "" {
		return n.WorkspaceID, nil
	}
	if wsFn != nil && n.RepoPrefix != "" {
		return wsFn(n.RepoPrefix), nil
	}
	return "", nil
}

func sameWorkspace(ctx context.Context, g graph_store.Store, nodeID, wsID string) (bool, error) {
	if wsID == "" {
		return true, nil
	}
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return false, err
	}
	if n == nil {
		return false, nil
	}
	return n.WorkspaceID == wsID || (n.WorkspaceID == "" && n.PkgName == wsID), nil
}
