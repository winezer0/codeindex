// Package contracts contains graph-wide contract resolution passes.
package contracts

import (
	"context"
	"github.com/winezer0/codeindex/resolver/contracts/matching"
	"github.com/winezer0/codeindex/resolver/contracts/matching/prefix"
	"github.com/winezer0/codeindex/resolver/contracts/matching/wrapper"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Options defines the graph-level callbacks needed during contract resolution.
type Options struct {
	RepoPrefix        string
	ReadSourceForNode func(*basetypes.Node) ([]byte, bool)
	ReadSourceForPath func(string) []byte
}

// Resolve performs full-graph contract resolution and writes derived edges into the graph.
// Returns the match result for testing and caller observation.
func Resolve(g memstore.ContextStore, opts Options) matching.MatchResult {
	if g == nil {
		return matching.MatchResult{}
	}
	EnrichFromDataflow(g)
	bindHandlerSymbols(g, opts.RepoPrefix)
	bindResolvedRouteSymbols(g, opts.RepoPrefix)
	reg := BuildRegistry(g, opts.RepoPrefix)
	inlineWrappers(g, reg, opts)
	joinPrefixes(g, reg, opts)
	result := matching.Match(reg)
	commitMatchedEdges(g, result)
	return result
}

func commitMatchedEdges(g memstore.ContextStore, result matching.MatchResult) {
	for _, link := range result.Matched {
		edge := matchEdge(link.Provider, link.Consumer, link.CrossRepo)
		if edge == nil {
			continue
		}
		g.AddEdge(edge)
	}
}

func inlineWrappers(g memstore.ContextStore, reg *contractmodel.Registry, opts Options) {
	if opts.ReadSourceForNode == nil {
		return
	}
	reverseEdges := make(map[string][]*basetypes.Edge)
	for _, e := range memstore.ReadAllEdges(context.Background(), g) {
		reverseEdges[e.To] = append(reverseEdges[e.To], e)
	}
	inlined := wrapper.InlineWrappers(
		reg.All(),
		func(id string) []*basetypes.Edge { return reverseEdges[id] },
		func(id string) *basetypes.Node { return memstore.ReadNode(context.Background(), g, id) },
		opts.ReadSourceForNode,
	)
	for _, c := range inlined {
		reg.Add(c)
	}
}

func joinPrefixes(g memstore.ContextStore, reg *contractmodel.Registry, opts Options) {
	if opts.ReadSourceForPath == nil {
		return
	}
	prefix.JoinRouterPrefixes(reg, scanFilePaths(g, opts.RepoPrefix), opts.ReadSourceForPath)
}

func scanFilePaths(g memstore.ContextStore, repoPrefix string) []string {
	seen := make(map[string]struct{})

	var paths []string
	for _, n := range ContractNodes(g, repoPrefix) {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths
}
