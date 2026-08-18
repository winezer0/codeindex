// Package testutil contains error-aware graph read helpers for tests.
package testutil

import (
	"context"
	"fmt"
	"iter"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type TestingT interface {
	Helper()
	Fatalf(format string, args ...any)
}

type nodeReader interface {
	GetNodeContext(context.Context, string) (*basetypes.Node, error)
}
type qualReader interface {
	GetNodeByQualNameContext(context.Context, string) (*basetypes.Node, error)
}
type nodesByNameReader interface {
	FindNodesByNameContext(context.Context, string) ([]*basetypes.Node, error)
}
type nodesByRepoReader interface {
	FindNodesByNameInRepoContext(context.Context, string, string) ([]*basetypes.Node, error)
}
type allNodesReader interface {
	AllNodesContext(context.Context) ([]*basetypes.Node, error)
}
type allEdgesReader interface {
	AllEdgesContext(context.Context) ([]*basetypes.Edge, error)
}
type outEdgesReader interface {
	GetOutEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
}
type inEdgesReader interface {
	GetInEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
}
type outEdgesByIDsReader interface {
	GetOutEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
}
type inEdgesByIDsReader interface {
	GetInEdgesByNodeIDsContext(context.Context, []string) (map[string][]*basetypes.Edge, error)
}
type repoEdgesReader interface {
	GetRepoEdgesContext(context.Context, string) ([]*basetypes.Edge, error)
}
type nodesByKindReader interface {
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
}
type edgesByKindReader interface {
	EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error)
}
type nodesByIDsReader interface {
	GetNodesByIDsContext(context.Context, []string) (map[string]*basetypes.Node, error)
}
type nodeCountReader interface {
	NodeCountContext(context.Context) (int, error)
}
type edgeCountReader interface {
	EdgeCountContext(context.Context) (int, error)
}
type statsReader interface {
	StatsContext(context.Context) (graph_store.GraphStats, error)
}
type repoStatsReader interface {
	RepoStatsContext(context.Context) (map[string]graph_store.GraphStats, error)
}
type repoPrefixesReader interface {
	RepoPrefixesContext(context.Context) ([]string, error)
}

type noTest struct{}

func (noTest) Helper()                           {}
func (noTest) Fatalf(format string, args ...any) { panic(fmt.Errorf(format, args...)) }

var noT TestingT = noTest{}

func NodeNoT(ctx context.Context, r nodeReader, id string) *basetypes.Node {
	return Node(noT, ctx, r, id)
}
func NodeByQualNameNoT(ctx context.Context, r qualReader, name string) *basetypes.Node {
	return NodeByQualName(noT, ctx, r, name)
}
func AllNodesNoT(ctx context.Context, r allNodesReader) []*basetypes.Node {
	return AllNodes(noT, ctx, r)
}
func AllEdgesNoT(ctx context.Context, r allEdgesReader) []*basetypes.Edge {
	return AllEdges(noT, ctx, r)
}
func OutEdgesNoT(ctx context.Context, r outEdgesReader, id string) []*basetypes.Edge {
	return OutEdges(noT, ctx, r, id)
}

func Node(t TestingT, ctx context.Context, r nodeReader, id string) *basetypes.Node {
	return read(t, func() (*basetypes.Node, error) { return r.GetNodeContext(ctx, id) })
}
func NodeByQualName(t TestingT, ctx context.Context, r qualReader, name string) *basetypes.Node {
	return read(t, func() (*basetypes.Node, error) { return r.GetNodeByQualNameContext(ctx, name) })
}
func NodesByName(t TestingT, ctx context.Context, r nodesByNameReader, name string) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.FindNodesByNameContext(ctx, name) })
}
func NodesByNameInRepo(t TestingT, ctx context.Context, r nodesByRepoReader, name, repo string) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.FindNodesByNameInRepoContext(ctx, name, repo) })
}
func NodesByQualNames(t TestingT, ctx context.Context, r graph_store.ContextReader, names []string) map[string]*basetypes.Node {
	return read(t, func() (map[string]*basetypes.Node, error) { return r.GetNodesByQualNamesContext(ctx, names) })
}
func NodesContaining(t TestingT, ctx context.Context, r graph_store.ContextReader, name string, limit int) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.FindNodesByNameContainingContext(ctx, name, limit) })
}
func NodesByNames(t TestingT, ctx context.Context, r graph_store.ContextReader, names []string) map[string][]*basetypes.Node {
	return read(t, func() (map[string][]*basetypes.Node, error) { return r.FindNodesByNamesContext(ctx, names) })
}
func FileNodes(t TestingT, ctx context.Context, r interface {
	GetFileNodesContext(context.Context, string) ([]*basetypes.Node, error)
}, path string) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.GetFileNodesContext(ctx, path) })
}
func RepoNodes(t TestingT, ctx context.Context, r interface {
	GetRepoNodesContext(context.Context, string) ([]*basetypes.Node, error)
}, repo string) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.GetRepoNodesContext(ctx, repo) })
}
func OutEdges(t TestingT, ctx context.Context, r outEdgesReader, id string) []*basetypes.Edge {
	return read(t, func() ([]*basetypes.Edge, error) { return r.GetOutEdgesContext(ctx, id) })
}
func InEdges(t TestingT, ctx context.Context, r inEdgesReader, id string) []*basetypes.Edge {
	return read(t, func() ([]*basetypes.Edge, error) { return r.GetInEdgesContext(ctx, id) })
}
func OutEdgesByNodeIDs(t TestingT, ctx context.Context, r outEdgesByIDsReader, ids []string) map[string][]*basetypes.Edge {
	return read(t, func() (map[string][]*basetypes.Edge, error) { return r.GetOutEdgesByNodeIDsContext(ctx, ids) })
}
func InEdgesByNodeIDs(t TestingT, ctx context.Context, r inEdgesByIDsReader, ids []string) map[string][]*basetypes.Edge {
	return read(t, func() (map[string][]*basetypes.Edge, error) { return r.GetInEdgesByNodeIDsContext(ctx, ids) })
}
func RepoEdges(t TestingT, ctx context.Context, r repoEdgesReader, repo string) []*basetypes.Edge {
	return read(t, func() ([]*basetypes.Edge, error) { return r.GetRepoEdgesContext(ctx, repo) })
}
func AllNodes(t TestingT, ctx context.Context, r allNodesReader) []*basetypes.Node {
	return read(t, func() ([]*basetypes.Node, error) { return r.AllNodesContext(ctx) })
}
func AllEdges(t TestingT, ctx context.Context, r allEdgesReader) []*basetypes.Edge {
	return read(t, func() ([]*basetypes.Edge, error) { return r.AllEdgesContext(ctx) })
}
func NodesByKind(t TestingT, ctx context.Context, r nodesByKindReader, kind basetypes.NodeKind) iter.Seq[*basetypes.Node] {
	return seqNodes(read(t, func() ([]*basetypes.Node, error) { return r.NodesByKindContext(ctx, kind) }))
}
func EdgesByKind(t TestingT, ctx context.Context, r edgesByKindReader, kind basetypes.EdgeKind) iter.Seq[*basetypes.Edge] {
	return seqEdges(read(t, func() ([]*basetypes.Edge, error) { return r.EdgesByKindContext(ctx, kind) }))
}
func NodesByIDs(t TestingT, ctx context.Context, r nodesByIDsReader, ids []string) map[string]*basetypes.Node {
	return read(t, func() (map[string]*basetypes.Node, error) { return r.GetNodesByIDsContext(ctx, ids) })
}
func NodeCount(t TestingT, ctx context.Context, r nodeCountReader) int {
	return read(t, func() (int, error) { return r.NodeCountContext(ctx) })
}
func EdgeCount(t TestingT, ctx context.Context, r edgeCountReader) int {
	return read(t, func() (int, error) { return r.EdgeCountContext(ctx) })
}
func Stats(t TestingT, ctx context.Context, r statsReader) graph_store.GraphStats {
	return read(t, func() (graph_store.GraphStats, error) { return r.StatsContext(ctx) })
}
func RepoStats(t TestingT, ctx context.Context, r repoStatsReader) map[string]graph_store.GraphStats {
	return read(t, func() (map[string]graph_store.GraphStats, error) { return r.RepoStatsContext(ctx) })
}
func RepoPrefixes(t TestingT, ctx context.Context, r repoPrefixesReader) []string {
	return read(t, func() ([]string, error) { return r.RepoPrefixesContext(ctx) })
}

func read[T any](t TestingT, fn func() (T, error)) T {
	t.Helper()
	value, err := fn()
	if err != nil {
		t.Fatalf("graph read failed: %v", err)
	}
	return value
}

func seqNodes(values []*basetypes.Node) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}
func seqEdges(values []*basetypes.Edge) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}
