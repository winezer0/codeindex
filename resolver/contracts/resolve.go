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
	Context           context.Context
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
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return matching.MatchResult{}
	}
	EnrichFromDataflow(ctx, g)
	bindHandlerSymbols(ctx, g, opts.RepoPrefix)
	bindResolvedRouteSymbols(ctx, g, opts.RepoPrefix)
	reg := BuildRegistry(ctx, g, opts.RepoPrefix)
	inlineWrappers(ctx, g, reg, opts)
	joinPrefixes(ctx, g, reg, opts)
	result := matching.Match(reg)
	commitMatchedEdges(ctx, g, result)
	return result
}

func commitMatchedEdges(ctx context.Context, g memstore.ContextStore, result matching.MatchResult) {
	for _, link := range result.Matched {
		edge := matchEdge(link.Provider, link.Consumer, link.CrossRepo)
		if edge == nil {
			continue
		}
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			return
		}
	}
}

func inlineWrappers(ctx context.Context, g memstore.ContextStore, reg *contractmodel.Registry, opts Options) {
	if opts.ReadSourceForNode == nil {
		return
	}
	reverseEdges := make(map[string][]*basetypes.Edge)
	edges, err := memstore.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return
	}
	for _, e := range edges {
		reverseEdges[e.To] = append(reverseEdges[e.To], e)
	}
	var callbackErr error
	inlined := wrapper.InlineWrappers(
		reg.All(),
		func(id string) []*basetypes.Edge { return reverseEdges[id] },
		func(id string) *basetypes.Node {
			if callbackErr != nil {
				return nil
			}
			node, readErr := g.GetNodeContext(ctx, id)
			if readErr != nil {
				callbackErr = readErr
				return nil
			}
			return node
		},
		opts.ReadSourceForNode,
	)
	if callbackErr != nil {
		return
	}
	for _, c := range inlined {
		reg.Add(c)
	}
}

func joinPrefixes(ctx context.Context, g memstore.ContextStore, reg *contractmodel.Registry, opts Options) {
	if opts.ReadSourceForPath == nil {
		return
	}
	prefix.JoinRouterPrefixes(reg, scanFilePaths(ctx, g, opts.RepoPrefix), opts.ReadSourceForPath)
}

func scanFilePaths(ctx context.Context, g memstore.ContextStore, repoPrefix string) []string {
	seen := make(map[string]struct{})

	var paths []string
	for _, n := range ContractNodes(ctx, g, repoPrefix) {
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
