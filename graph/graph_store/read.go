package graph_store

import (
	"context"
	"iter"

	"github.com/winezer0/parser/basetypes"
)

func MustReadNode(ctx context.Context, r ContextReader, id string) *basetypes.Node {
	return mustRead(r.GetNodeContext(ctx, id))
}
func MustReadNodeByQualName(ctx context.Context, r ContextReader, name string) *basetypes.Node {
	return mustRead(r.GetNodeByQualNameContext(ctx, name))
}
func MustReadNodesByName(ctx context.Context, r ContextReader, name string) []*basetypes.Node {
	return mustRead(r.FindNodesByNameContext(ctx, name))
}
func MustReadNodesByNameInRepo(ctx context.Context, r ContextReader, name, repo string) []*basetypes.Node {
	return mustRead(r.FindNodesByNameInRepoContext(ctx, name, repo))
}
func MustReadNodesByQualNames(ctx context.Context, r ContextReader, names []string) map[string]*basetypes.Node {
	return mustRead(r.GetNodesByQualNamesContext(ctx, names))
}
func MustReadNodesContaining(ctx context.Context, r ContextReader, name string, limit int) []*basetypes.Node {
	return mustRead(r.FindNodesByNameContainingContext(ctx, name, limit))
}
func MustReadNodesByNames(ctx context.Context, r ContextReader, names []string) map[string][]*basetypes.Node {
	return mustRead(r.FindNodesByNamesContext(ctx, names))
}
func MustReadFileNodes(ctx context.Context, r ContextReader, path string) []*basetypes.Node {
	return mustRead(r.GetFileNodesContext(ctx, path))
}
func MustReadRepoNodes(ctx context.Context, r ContextReader, repo string) []*basetypes.Node {
	return mustRead(r.GetRepoNodesContext(ctx, repo))
}
func MustReadOutEdges(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	return mustRead(r.GetOutEdgesContext(ctx, id))
}
func MustReadInEdges(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	return mustRead(r.GetInEdgesContext(ctx, id))
}
func MustReadOutEdgesByNodeIDs(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	return mustRead(r.GetOutEdgesByNodeIDsContext(ctx, ids))
}
func MustReadInEdgesByNodeIDs(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	return mustRead(r.GetInEdgesByNodeIDsContext(ctx, ids))
}
func MustReadRepoEdges(ctx context.Context, r ContextReader, repo string) []*basetypes.Edge {
	return mustRead(r.GetRepoEdgesContext(ctx, repo))
}
func MustReadAllNodes(ctx context.Context, r ContextReader) []*basetypes.Node {
	return mustRead(r.AllNodesContext(ctx))
}
func MustReadAllEdges(ctx context.Context, r ContextReader) []*basetypes.Edge {
	return mustRead(r.AllEdgesContext(ctx))
}
func MustReadNodesByKind(ctx context.Context, r ContextReader, kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return sliceNodes(mustRead(r.NodesByKindContext(ctx, kind)))
}
func MustReadEdgesByKind(ctx context.Context, r ContextReader, kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return sliceEdges(mustRead(r.EdgesByKindContext(ctx, kind)))
}
func MustReadEdgesWithUnresolvedTarget(ctx context.Context, r ContextReader) iter.Seq[*basetypes.Edge] {
	return sliceEdges(mustRead(r.EdgesWithUnresolvedTargetContext(ctx)))
}
func MustReadNodesByIDs(ctx context.Context, r ContextReader, ids []string) map[string]*basetypes.Node {
	return mustRead(r.GetNodesByIDsContext(ctx, ids))
}
func MustReadNodeCount(ctx context.Context, r ContextReader) int {
	return mustRead(r.NodeCountContext(ctx))
}
func MustReadEdgeCount(ctx context.Context, r ContextReader) int {
	return mustRead(r.EdgeCountContext(ctx))
}
func MustReadStats(ctx context.Context, r ContextReader) GraphStats {
	return mustRead(r.StatsContext(ctx))
}
func MustReadRepoStats(ctx context.Context, r ContextReader) map[string]GraphStats {
	return mustRead(r.RepoStatsContext(ctx))
}
func MustReadRepoPrefixes(ctx context.Context, r ContextReader) []string {
	return mustRead(r.RepoPrefixesContext(ctx))
}
func MustReadEdgeIdentityRevisions(ctx context.Context, r ContextReader) int {
	return mustRead(r.EdgeIdentityRevisionsContext(ctx))
}
func VerifyEdgeIdentities(ctx context.Context, r ContextReader) error {
	return r.VerifyEdgeIdentitiesContext(ctx)
}

func mustRead[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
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
