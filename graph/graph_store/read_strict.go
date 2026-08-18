package graph_store

import (
	"context"
	"iter"

	"github.com/winezer0/parser/basetypes"
)

// The Strict helpers preserve backend errors. The legacy Read* helpers remain
// only for non-critical presentation paths that intentionally treat a missing
// value as empty; resolver and indexer code should use these helpers.
func ReadNodeStrict(ctx context.Context, r ContextReader, id string) (*basetypes.Node, error) {
	return r.GetNodeContext(ctx, id)
}
func ReadNodeByQualNameStrict(ctx context.Context, r ContextReader, name string) (*basetypes.Node, error) {
	return r.GetNodeByQualNameContext(ctx, name)
}
func ReadNodesByNameStrict(ctx context.Context, r ContextReader, name string) ([]*basetypes.Node, error) {
	return r.FindNodesByNameContext(ctx, name)
}
func ReadNodesByNameInRepoStrict(ctx context.Context, r ContextReader, name, repo string) ([]*basetypes.Node, error) {
	return r.FindNodesByNameInRepoContext(ctx, name, repo)
}
func ReadNodesByQualNamesStrict(ctx context.Context, r ContextReader, names []string) (map[string]*basetypes.Node, error) {
	return r.GetNodesByQualNamesContext(ctx, names)
}
func ReadNodesContainingStrict(ctx context.Context, r ContextReader, name string, limit int) ([]*basetypes.Node, error) {
	return r.FindNodesByNameContainingContext(ctx, name, limit)
}
func ReadNodesByNamesStrict(ctx context.Context, r ContextReader, names []string) (map[string][]*basetypes.Node, error) {
	return r.FindNodesByNamesContext(ctx, names)
}
func ReadFileNodesStrict(ctx context.Context, r ContextReader, path string) ([]*basetypes.Node, error) {
	return r.GetFileNodesContext(ctx, path)
}
func ReadRepoNodesStrict(ctx context.Context, r ContextReader, repo string) ([]*basetypes.Node, error) {
	return r.GetRepoNodesContext(ctx, repo)
}
func ReadOutEdgesStrict(ctx context.Context, r ContextReader, id string) ([]*basetypes.Edge, error) {
	return r.GetOutEdgesContext(ctx, id)
}
func ReadInEdgesStrict(ctx context.Context, r ContextReader, id string) ([]*basetypes.Edge, error) {
	return r.GetInEdgesContext(ctx, id)
}
func ReadOutEdgesByNodeIDsStrict(ctx context.Context, r ContextReader, ids []string) (map[string][]*basetypes.Edge, error) {
	return r.GetOutEdgesByNodeIDsContext(ctx, ids)
}
func ReadInEdgesByNodeIDsStrict(ctx context.Context, r ContextReader, ids []string) (map[string][]*basetypes.Edge, error) {
	return r.GetInEdgesByNodeIDsContext(ctx, ids)
}
func ReadRepoEdgesStrict(ctx context.Context, r ContextReader, repo string) ([]*basetypes.Edge, error) {
	return r.GetRepoEdgesContext(ctx, repo)
}
func ReadAllNodesStrict(ctx context.Context, r ContextReader) ([]*basetypes.Node, error) {
	return r.AllNodesContext(ctx)
}
func ReadAllEdgesStrict(ctx context.Context, r ContextReader) ([]*basetypes.Edge, error) {
	return r.AllEdgesContext(ctx)
}
func ReadNodesByKindStrict(ctx context.Context, r ContextReader, kind basetypes.NodeKind) (iter.Seq[*basetypes.Node], error) {
	values, err := r.NodesByKindContext(ctx, kind)
	return sliceNodes(values), err
}
func ReadEdgesByKindStrict(ctx context.Context, r ContextReader, kind basetypes.EdgeKind) (iter.Seq[*basetypes.Edge], error) {
	values, err := r.EdgesByKindContext(ctx, kind)
	return sliceEdges(values), err
}
func ReadEdgesWithUnresolvedTargetStrict(ctx context.Context, r ContextReader) (iter.Seq[*basetypes.Edge], error) {
	values, err := r.EdgesWithUnresolvedTargetContext(ctx)
	return sliceEdges(values), err
}
func ReadNodesByIDsStrict(ctx context.Context, r ContextReader, ids []string) (map[string]*basetypes.Node, error) {
	return r.GetNodesByIDsContext(ctx, ids)
}
func ReadNodeCountStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.NodeCountContext(ctx)
}
func ReadEdgeCountStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.EdgeCountContext(ctx)
}
func ReadStatsStrict(ctx context.Context, r ContextReader) (GraphStats, error) {
	return r.StatsContext(ctx)
}
func ReadRepoStatsStrict(ctx context.Context, r ContextReader) (map[string]GraphStats, error) {
	return r.RepoStatsContext(ctx)
}
func ReadRepoPrefixesStrict(ctx context.Context, r ContextReader) ([]string, error) {
	return r.RepoPrefixesContext(ctx)
}
func ReadEdgeIdentityRevisionsStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.EdgeIdentityRevisionsContext(ctx)
}

func sliceNodes(values []*basetypes.Node) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}

func sliceEdges(values []*basetypes.Edge) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}
