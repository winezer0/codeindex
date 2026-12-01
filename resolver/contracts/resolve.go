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
	reg, inputs, err := prepareContractRegistry(ctx, g, opts)
	if err != nil {
		return matching.MatchResult{}, err
	}
	inlineWrappers(reg, inputs, opts)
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

type wrapperGraphInputs struct {
	nodes        map[string]*basetypes.Node
	reverseEdges map[string][]*basetypes.Edge
}

// prepareContractRegistry shares one snapshot across consecutive graph reads without retaining its reader.
func prepareContractRegistry(ctx context.Context, g graph_store.ContextGraphWriter, opts Options) (*contractmodel.Registry, wrapperGraphInputs, error) {
	var reg *contractmodel.Registry
	var inputs wrapperGraphInputs
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		reg, err = BuildRegistry(ctx, reader, opts.RepoPrefix)
		if err != nil || opts.ReadSourceForNode == nil {
			return err
		}
		inputs, err = readWrapperGraphInputs(ctx, reader)
		return err
	})
	return reg, inputs, err
}

// readWrapperGraphInputs materializes callback data while the consistent read session is open.
func readWrapperGraphInputs(ctx context.Context, reader graph_store.ContextReader) (wrapperGraphInputs, error) {
	inputs := wrapperGraphInputs{}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, reader)
	if err != nil {
		return inputs, err
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, reader)
	if err != nil {
		return inputs, err
	}
	inputs.nodes = make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if node.Kind == basetypes.KindContract {
			// Keep registry metadata detached from nodes exposed to source callbacks.
			node = graph_store.CloneNode(node)
		}
		inputs.nodes[node.ID] = node
	}
	inputs.reverseEdges = make(map[string][]*basetypes.Edge)
	for _, edge := range edges {
		inputs.reverseEdges[edge.To] = append(inputs.reverseEdges[edge.To], edge)
	}
	return inputs, nil
}

// inlineWrappers invokes source callbacks only after the graph read session has closed.
func inlineWrappers(reg *contractmodel.Registry, inputs wrapperGraphInputs, opts Options) {
	if opts.ReadSourceForNode == nil {
		return
	}
	inlined := wrapper.InlineWrappers(
		reg.All(),
		func(id string) []*basetypes.Edge { return inputs.reverseEdges[id] },
		func(id string) *basetypes.Node { return inputs.nodes[id] },
		opts.ReadSourceForNode,
	)
	for _, c := range inlined {
		reg.Add(c)
	}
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
