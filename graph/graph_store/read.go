package graph_store

import (
	"context"
	"iter"

	"github.com/winezer0/parser/basetypes"
)

func ReadNode(ctx context.Context, r ContextReader, id string) *basetypes.Node {
	v, _ := r.GetNodeContext(ctx, id)
	return v
}
func ReadNodeByQualName(ctx context.Context, r ContextReader, name string) *basetypes.Node {
	v, _ := r.GetNodeByQualNameContext(ctx, name)
	return v
}
func ReadNodesByName(ctx context.Context, r ContextReader, name string) []*basetypes.Node {
	v, _ := r.FindNodesByNameContext(ctx, name)
	return v
}
func ReadNodesByNameInRepo(ctx context.Context, r ContextReader, name, repo string) []*basetypes.Node {
	v, _ := r.FindNodesByNameInRepoContext(ctx, name, repo)
	return v
}
func ReadNodesByQualNames(ctx context.Context, r ContextReader, names []string) map[string]*basetypes.Node {
	v, _ := r.GetNodesByQualNamesContext(ctx, names)
	return v
}
func ReadNodesContaining(ctx context.Context, r ContextReader, name string, limit int) []*basetypes.Node {
	v, _ := r.FindNodesByNameContainingContext(ctx, name, limit)
	return v
}
func ReadNodesByNames(ctx context.Context, r ContextReader, names []string) map[string][]*basetypes.Node {
	v, _ := r.FindNodesByNamesContext(ctx, names)
	return v
}
func ReadFileNodes(ctx context.Context, r ContextReader, path string) []*basetypes.Node {
	v, _ := r.GetFileNodesContext(ctx, path)
	return v
}
func ReadRepoNodes(ctx context.Context, r ContextReader, repo string) []*basetypes.Node {
	v, _ := r.GetRepoNodesContext(ctx, repo)
	return v
}
func ReadOutEdges(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	v, _ := r.GetOutEdgesContext(ctx, id)
	return v
}
func ReadInEdges(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	v, _ := r.GetInEdgesContext(ctx, id)
	return v
}
func ReadOutEdgesByNodeIDs(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	v, _ := r.GetOutEdgesByNodeIDsContext(ctx, ids)
	return v
}
func ReadInEdgesByNodeIDs(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	v, _ := r.GetInEdgesByNodeIDsContext(ctx, ids)
	return v
}
func ReadRepoEdges(ctx context.Context, r ContextReader, repo string) []*basetypes.Edge {
	v, _ := r.GetRepoEdgesContext(ctx, repo)
	return v
}
func ReadAllNodes(ctx context.Context, r ContextReader) []*basetypes.Node {
	v, _ := r.AllNodesContext(ctx)
	return v
}
func ReadAllEdges(ctx context.Context, r ContextReader) []*basetypes.Edge {
	v, _ := r.AllEdgesContext(ctx)
	return v
}
func ReadNodesByKind(ctx context.Context, r ContextReader, kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	v, _ := r.NodesByKindContext(ctx, kind)
	return sliceNodes(v)
}
func ReadEdgesByKind(ctx context.Context, r ContextReader, kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	v, _ := r.EdgesByKindContext(ctx, kind)
	return sliceEdges(v)
}
func ReadEdgesWithUnresolvedTarget(ctx context.Context, r ContextReader) iter.Seq[*basetypes.Edge] {
	v, _ := r.EdgesWithUnresolvedTargetContext(ctx)
	return sliceEdges(v)
}
func ReadNodesByIDs(ctx context.Context, r ContextReader, ids []string) map[string]*basetypes.Node {
	v, _ := r.GetNodesByIDsContext(ctx, ids)
	return v
}
func ReadNodeCount(ctx context.Context, r ContextReader) int {
	v, _ := r.NodeCountContext(ctx)
	return v
}
func ReadEdgeCount(ctx context.Context, r ContextReader) int {
	v, _ := r.EdgeCountContext(ctx)
	return v
}
func ReadStats(ctx context.Context, r ContextReader) GraphStats {
	v, _ := r.StatsContext(ctx)
	return v
}
func ReadRepoStats(ctx context.Context, r ContextReader) map[string]GraphStats {
	v, _ := r.RepoStatsContext(ctx)
	return v
}
func ReadRepoPrefixes(ctx context.Context, r ContextReader) []string {
	v, _ := r.RepoPrefixesContext(ctx)
	return v
}
func ReadEdgeIdentityRevisions(ctx context.Context, r ContextReader) int {
	v, _ := r.EdgeIdentityRevisionsContext(ctx)
	return v
}
func VerifyEdgeIdentities(ctx context.Context, r ContextReader) error {
	return r.VerifyEdgeIdentitiesContext(ctx)
}

func sliceNodes(values []*basetypes.Node) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, v := range values {
			if !yield(v) {
				return
			}
		}
	}
}
func sliceEdges(values []*basetypes.Edge) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, v := range values {
			if !yield(v) {
				return
			}
		}
	}
}
