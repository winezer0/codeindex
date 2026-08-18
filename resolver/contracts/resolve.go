// Package contracts contains graph-wide contract resolution passes.
package contracts

import (
	"context"
	"errors"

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
func Resolve(g memstore.ContextStore, opts Options) (matching.MatchResult, error) {
	if g == nil {
		return matching.MatchResult{}, nil
	}
	ctx := opts.Context
	if ctx == nil {
		return matching.MatchResult{}, errors.New("contracts: nil context")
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
	reg, err := BuildRegistry(ctx, g, opts.RepoPrefix)
	if err != nil {
		return matching.MatchResult{}, err
	}
	if err := inlineWrappers(ctx, g, reg, opts); err != nil {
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

func commitMatchedEdges(ctx context.Context, g memstore.ContextStore, result matching.MatchResult) error {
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

func inlineWrappers(ctx context.Context, g memstore.ContextStore, reg *contractmodel.Registry, opts Options) error {
	if opts.ReadSourceForNode == nil {
		return nil
	}
	reverseEdges := make(map[string][]*basetypes.Edge)
	edges, err := memstore.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return err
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
		return callbackErr
	}
	for _, c := range inlined {
		reg.Add(c)
	}
	return nil
}

func joinPrefixes(ctx context.Context, g memstore.ContextStore, reg *contractmodel.Registry, opts Options) error {
	if opts.ReadSourceForPath == nil {
		return nil
	}
	paths, err := scanFilePaths(ctx, g, opts.RepoPrefix)
	if err != nil {
		return err
	}
	prefix.JoinRouterPrefixes(reg, paths, opts.ReadSourceForPath)
	return nil
}

func scanFilePaths(ctx context.Context, g memstore.ContextStore, repoPrefix string) ([]string, error) {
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
