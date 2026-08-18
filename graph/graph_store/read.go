package graph_store

import (
	"context"
	"iter"

	"github.com/winezer0/parser/basetypes"
)

func ReadNodeOrZero(ctx context.Context, r ContextReader, id string) *basetypes.Node {
	return readOrZero(r.GetNodeContext(ctx, id))
}
func ReadNodeByQualNameOrZero(ctx context.Context, r ContextReader, name string) *basetypes.Node {
	return readOrZero(r.GetNodeByQualNameContext(ctx, name))
}
func ReadNodesByNameOrZero(ctx context.Context, r ContextReader, name string) []*basetypes.Node {
	return readOrZero(r.FindNodesByNameContext(ctx, name))
}
func ReadNodesByNameInRepoOrZero(ctx context.Context, r ContextReader, name, repo string) []*basetypes.Node {
	return readOrZero(r.FindNodesByNameInRepoContext(ctx, name, repo))
}
func ReadNodesByQualNamesOrZero(ctx context.Context, r ContextReader, names []string) map[string]*basetypes.Node {
	return readOrZero(r.GetNodesByQualNamesContext(ctx, names))
}
func ReadNodesContainingOrZero(ctx context.Context, r ContextReader, name string, limit int) []*basetypes.Node {
	return readOrZero(r.FindNodesByNameContainingContext(ctx, name, limit))
}
func ReadNodesByNamesOrZero(ctx context.Context, r ContextReader, names []string) map[string][]*basetypes.Node {
	return readOrZero(r.FindNodesByNamesContext(ctx, names))
}
func ReadFileNodesOrZero(ctx context.Context, r ContextReader, path string) []*basetypes.Node {
	return readOrZero(r.GetFileNodesContext(ctx, path))
}
func ReadRepoNodesOrZero(ctx context.Context, r ContextReader, repo string) []*basetypes.Node {
	return readOrZero(r.GetRepoNodesContext(ctx, repo))
}
func ReadOutEdgesOrZero(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	return readOrZero(r.GetOutEdgesContext(ctx, id))
}
func ReadInEdgesOrZero(ctx context.Context, r ContextReader, id string) []*basetypes.Edge {
	return readOrZero(r.GetInEdgesContext(ctx, id))
}
func ReadOutEdgesByNodeIDsOrZero(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	return readOrZero(r.GetOutEdgesByNodeIDsContext(ctx, ids))
}
func ReadInEdgesByNodeIDsOrZero(ctx context.Context, r ContextReader, ids []string) map[string][]*basetypes.Edge {
	return readOrZero(r.GetInEdgesByNodeIDsContext(ctx, ids))
}
func ReadRepoEdgesOrZero(ctx context.Context, r ContextReader, repo string) []*basetypes.Edge {
	return readOrZero(r.GetRepoEdgesContext(ctx, repo))
}
func ReadAllNodesOrZero(ctx context.Context, r ContextReader) []*basetypes.Node {
	return readOrZero(r.AllNodesContext(ctx))
}
func ReadAllEdgesOrZero(ctx context.Context, r ContextReader) []*basetypes.Edge {
	return readOrZero(r.AllEdgesContext(ctx))
}
func ReadNodesByKindOrZero(ctx context.Context, r ContextReader, kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return sliceNodes(readOrZero(r.NodesByKindContext(ctx, kind)))
}
func ReadEdgesByKindOrZero(ctx context.Context, r ContextReader, kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return sliceEdges(readOrZero(r.EdgesByKindContext(ctx, kind)))
}
func ReadEdgesWithUnresolvedTargetOrZero(ctx context.Context, r ContextReader) iter.Seq[*basetypes.Edge] {
	return sliceEdges(readOrZero(r.EdgesWithUnresolvedTargetContext(ctx)))
}
func ReadNodesByIDsOrZero(ctx context.Context, r ContextReader, ids []string) map[string]*basetypes.Node {
	return readOrZero(r.GetNodesByIDsContext(ctx, ids))
}
func ReadNodeCountOrZero(ctx context.Context, r ContextReader) int {
	return readOrZero(r.NodeCountContext(ctx))
}
func ReadEdgeCountOrZero(ctx context.Context, r ContextReader) int {
	return readOrZero(r.EdgeCountContext(ctx))
}
func ReadStatsOrZero(ctx context.Context, r ContextReader) GraphStats {
	return readOrZero(r.StatsContext(ctx))
}
func ReadRepoStatsOrZero(ctx context.Context, r ContextReader) map[string]GraphStats {
	return readOrZero(r.RepoStatsContext(ctx))
}
func ReadRepoPrefixesOrZero(ctx context.Context, r ContextReader) []string {
	return readOrZero(r.RepoPrefixesContext(ctx))
}
func ReadEdgeIdentityRevisionsOrZero(ctx context.Context, r ContextReader) int {
	return readOrZero(r.EdgeIdentityRevisionsContext(ctx))
}
func VerifyEdgeIdentities(ctx context.Context, r ContextReader) error {
	return r.VerifyEdgeIdentitiesContext(ctx)
}

func readOrZero[T any](value T, err error) T {
	if err != nil {
		var zero T
		return zero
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
