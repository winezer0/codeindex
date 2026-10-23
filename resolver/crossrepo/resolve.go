package crossrepo

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver"
	"github.com/winezer0/parser/basetypes"
)

type CrossRepoResolver struct {
	g           graph_store.ContextGraphWriter
	workspaceFn func(repoPrefix string) string
}

// crossRepoRun owns all indexes and caches for one ResolveAll invocation.
// Keeping this state out of CrossRepoResolver makes concurrent runs independent.
type crossRepoRun struct {
	*CrossRepoResolver
	cache *scopeCache
}
type crossRepoInputs struct {
	edges []*basetypes.Edge
}

// NewCrossRepoResolver creates a resolver whose operations receive their
// cancellation context explicitly through ResolveAll.
func NewCrossRepoResolver(g graph_store.ContextGraphWriter) *CrossRepoResolver {
	return &CrossRepoResolver{g: g}
}
func (cr *CrossRepoResolver) SetWorkspaceMembership(fn func(repoPrefix string) string) {
	cr.workspaceFn = fn
}
func (cr *CrossRepoResolver) ResolveAll(ctx context.Context) (int, error) {
	if ctx == nil {
		return 0, graph_store.ErrNilContext
	}
	inputs, err := buildCrossRepoInputs(ctx, cr.g)
	if err != nil {
		return 0, err
	}
	run := &crossRepoRun{
		CrossRepoResolver: cr,
		cache:             newScopeCache(cr.g),
	}
	count := 0
	for _, e := range inputs.edges {
		if err := ctx.Err(); err != nil {
			return count, err
		}
		if e == nil || isResolved(e.To) || lexicalLookupBlocksFallback(e) {
			continue
		}
		if e.Kind == basetypes.EdgeCalls {
			resolved, err := run.resolveCall(ctx, e)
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
func buildCrossRepoInputs(ctx context.Context, g graph_store.ContextGraphWriter) (crossRepoInputs, error) {
	var inputs crossRepoInputs
	build := func(reader graph_store.ContextReader) error {
		var err error
		inputs.edges, err = graph_store.ReadAllEdgesStrict(ctx, reader)
		return err
	}
	if provider, ok := g.(graph_store.ContextReadSessionProvider); ok {
		return inputs, provider.WithContextReadSession(ctx, build)
	}
	return inputs, build(g)
}
func (cr *crossRepoRun) resolveCall(ctx context.Context, e *basetypes.Edge) (bool, error) {
	target := extractCrossRepoName(e.To)
	if target == "" {
		return false, nil
	}
	wsID, err := callerWorkspace(ctx, cr.g, e.From, cr.workspaceFn)
	if err != nil {
		return false, err
	}
	cands, err := cr.cache.Candidates(ctx, wsID, target)
	if err != nil {
		return false, err
	}
	if len(cands) == 0 {
		return false, nil
	}
	cands = resolver.FilterCallCandidatesByArity(e, cands)
	if len(cands) == 0 {
		return false, nil
	}
	callerRepo, err := callerRepoIdentity(ctx, cr.g, e.From)
	if err != nil {
		return false, err
	}
	cands = crossRepositoryCandidates(cands, callerRepo)
	if len(cands) == 0 {
		return false, nil
	}
	if wsID != "" {
		for _, c := range cands {
			same, err := sameWorkspace(ctx, cr.g, c.ID, wsID)
			if err != nil {
				return false, err
			}
			if same {
				result := annotateCandidateMeta(e, cands, "crossrepo_call_workspace")
				if result.Changed {
					if err := cr.g.PersistEdgeAttributesContext(ctx, e); err != nil {
						return false, err
					}
				}
				if result.CandidateConflict {
					return false, nil
				}
				return true, nil
			}
		}
		return false, nil
	}
	if crs := cands[0]; crs != nil {
		result := annotateCandidateMeta(e, cands, "crossrepo_call_fallback")
		if result.Changed {
			if err := cr.g.PersistEdgeAttributesContext(ctx, e); err != nil {
				return false, err
			}
		}
		if result.CandidateConflict {
			return false, nil
		}
		return true, nil
	}
	return false, nil
}
func (cr *crossRepoRun) rewriteEdge(ctx context.Context, e *basetypes.Edge, newTo, origin string) error {
	e.Origin = origin
	changed, err := graph_store.RewriteEdgeTarget(ctx, cr.g, e, newTo)
	if err != nil {
		return err
	}
	if !changed {
		return cr.g.PersistEdgeAttributesContext(ctx, e)
	}
	return nil
}
func isResolved(to string) bool {
	return !isCanonicalUnresolvedTarget(to)
}

// callerRepoIdentity returns the repository boundary used by cross-repository matching.
func callerRepoIdentity(ctx context.Context, g graph_store.ContextReader, nodeID string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil || n == nil {
		return "", err
	}
	if n.RepoPrefix != "" {
		return n.RepoPrefix, nil
	}
	return n.PkgName, nil
}

// crossRepositoryCandidates removes candidates owned by the caller repository.
func crossRepositoryCandidates(candidates []*basetypes.Node, callerRepo string) []*basetypes.Node {
	if callerRepo == "" {
		return candidates
	}
	result := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil {
			continue
		}
		candidateRepo := candidate.RepoPrefix
		if candidateRepo == "" {
			candidateRepo = candidate.PkgName
		}
		if candidateRepo != "" && candidateRepo != callerRepo {
			result = append(result, candidate)
		}
	}
	return result
}
func extractCrossRepoName(nodeID string) string {
	if target, ok := repoutils.ParseUnresolvedTarget(nodeID); ok {
		return toNodeSymbolName(target)
	}
	toNode := basetypes.ToNodeFromID(nodeID)
	if !toNode.IsResolved {
		return toNodeSymbolName(toNode)
	}
	if idx := strings.LastIndex(nodeID, "::"); idx >= 0 {
		return nodeID[idx+2:]
	}
	return ""
}
func callerWorkspace(ctx context.Context, g graph_store.ContextReader, nodeID string, wsFn func(string) string) (string, error) {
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
func sameWorkspace(ctx context.Context, g graph_store.ContextReader, nodeID, wsID string) (bool, error) {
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

// lexicalLookupBlocksFallback preserves parser-owned scope decisions across resolver passes.
func lexicalLookupBlocksFallback(edge *basetypes.Edge) bool {
	state, _ := edge.Meta[basetypes.MetaLexicalState].(string)
	return state != "" && state != basetypes.LexicalAbsent
}
