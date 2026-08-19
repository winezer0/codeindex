// Package contracts contains graph-wide contract resolution passes.
package contracts

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/contracts/matching"
	"github.com/winezer0/codeindex/resolver/contracts/matching/prefix"
	"github.com/winezer0/codeindex/resolver/contracts/matching/wrapper"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// Options defines the graph-level callbacks needed during contract resolution.
type Options struct {
	Context           context.Context
	RepoPrefix        string
	ReadSourceForNode func(*basetypes.Node) ([]byte, bool)
	ReadSourceForPath func(string) []byte
}

func withContractReadSession(ctx context.Context, g graph_store.ContextGraphWriter, fn func(graph_store.ContextReader) error) error {
	if provider, ok := g.(graph_store.ContextReadSessionProvider); ok {
		return provider.WithContextReadSession(ctx, fn)
	}
	return fn(g)
}

// Resolve performs full-graph contract resolution and writes derived edges into the graph.
// Returns the match result for testing and caller observation.
func Resolve(g graph_store.ContextGraphWriter, opts Options) (matching.MatchResult, error) {
	if g == nil {
		return matching.MatchResult{}, nil
	}
	ctx := opts.Context
	if ctx == nil {
		return matching.MatchResult{}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return matching.MatchResult{}, err
	}
	if _, err := EnrichFromDataflow(ctx, g); err != nil {
		return matching.MatchResult{}, err
	}
	if err := bindHandlerSymbols(ctx, g, opts.RepoPrefix); err != nil {
		return matching.MatchResult{}, err
	}
	if err := bindResolvedRouteSymbols(ctx, g, opts.RepoPrefix); err != nil {
		return matching.MatchResult{}, err
	}
	var reg *contractmodel.Registry
	var err error
	err = withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		reg, err = BuildRegistry(ctx, reader, opts.RepoPrefix)
		return err
	})
	if err != nil {
		return matching.MatchResult{}, err
	}
	if err := inlineWrappers(ctx, g, reg, opts); err != nil {
		return matching.MatchResult{}, err
	}
	if err := resolveRouterContexts(ctx, g, reg, opts.RepoPrefix); err != nil {
		return matching.MatchResult{}, err
	}
	if err := joinPrefixes(ctx, g, reg, opts); err != nil {
		return matching.MatchResult{}, err
	}
	result := matching.Match(reg)
	if err := commitMatchedEdges(ctx, g, result); err != nil {
		return result, err
	}
	return result, nil
}

func commitMatchedEdges(ctx context.Context, g graph_store.ContextGraphWriter, result matching.MatchResult) error {
	for _, link := range result.Matched {
		edge := matchEdge(link.Provider, link.Consumer, link.CrossRepo)
		if edge == nil {
			continue
		}
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
	}
	return nil
}

func inlineWrappers(ctx context.Context, g graph_store.ContextGraphWriter, reg *contractmodel.Registry, opts Options) error {
	if opts.ReadSourceForNode == nil {
		return nil
	}
	var edges []*basetypes.Edge
	var nodes map[string]*basetypes.Node
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		edges, err = graph_store.ReadAllEdgesStrict(ctx, reader)
		if err != nil {
			return err
		}
		allNodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
		if err != nil {
			return err
		}
		nodes = make(map[string]*basetypes.Node, len(allNodes))
		for _, node := range allNodes {
			if node != nil {
				nodes[node.ID] = node
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	reverseEdges := make(map[string][]*basetypes.Edge)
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
			return nodes[id]
		},
		opts.ReadSourceForNode,
	)
	if callbackErr != nil {
		return callbackErr
	}
	for _, c := range inlined {
		reg.Add(c)
	}
	return nil
}

func joinPrefixes(ctx context.Context, g graph_store.ContextGraphWriter, reg *contractmodel.Registry, opts Options) error {
	if opts.ReadSourceForPath == nil {
		return nil
	}
	var paths []string
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		paths, err = scanFilePaths(ctx, reader, opts.RepoPrefix)
		return err
	})
	if err != nil {
		return err
	}
	prefix.JoinRouterPrefixes(reg, paths, opts.ReadSourceForPath)
	return nil
}

func scanFilePaths(ctx context.Context, g graph_store.ContextReader, repoPrefix string) ([]string, error) {
	seen := make(map[string]struct{})

	var paths []string
	nodes, err := ContractNodes(ctx, g, repoPrefix)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n == nil || n.FilePath == "" {
			continue
		}
		if _, ok := seen[n.FilePath]; ok {
			continue
		}
		seen[n.FilePath] = struct{}{}
		paths = append(paths, n.FilePath)
	}
	return paths, nil
}
