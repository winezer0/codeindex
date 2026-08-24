package passes

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveSpeculativeDispatch creates speculative dispatch edges for
// tagged blind-spot call shapes (computed member calls, getattr-style dispatch).
// Returns the number of speculative edges created.
func ResolveSpeculativeDispatch(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	existing := map[string]bool{}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, err
	}
	for e := range edges {
		if e == nil {
			continue
		}
		if e.Meta != nil {
			if _, ok := e.Meta[basetypes.MetaSpeculative]; ok {
				continue
			}
		}
		if !isSpeculativeUnresolvedTarget(e.To) {
			existing[e.From+"\x00"+e.To] = true
		}
	}

	type specEdge struct {
		from, to, file, key string
		line, n             int
	}
	var specs []specEdge
	seen := map[string]bool{}
	for e := range edges {
		if e == nil || e.Meta == nil {
			continue
		}
		shape, _ := e.Meta[basetypes.MetaDynShape].(string)
		if shape == "" {
			continue
		}
		key, _ := e.Meta[basetypes.MetaDynKey].(string)
		if key == "" {
			continue
		}
		cands, err := findByName(ctx, g, key)
		if err != nil {
			return 0, err
		}
		if len(cands) == 0 || len(cands) > 40 {
			continue
		}
		for _, c := range cands {
			if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
				continue
			}
			if isSpeculativeUnresolvedTarget(c.ID) {
				continue
			}
			if existing[e.From+"\x00"+c.ID] {
				continue
			}
			k := e.From + "\x00" + c.ID
			if seen[k] {
				continue
			}
			seen[k] = true
			specs = append(specs, specEdge{
				from: e.From, to: c.ID, file: e.SourceFile, line: e.Line, key: key, n: len(cands),
			})
		}
	}

	created := 0
	for _, s := range specs {
		conf := 1.0 / float64(s.n)
		if s.n > 12 {
			conf = 0.05
		}
		if conf > 0.45 {
			conf = 0.45
		}
		if conf < 0.05 {
			conf = 0.05
		}
		if err := g.AddEdgeContext(ctx, &basetypes.Edge{
			From: s.from, To: s.to, Kind: basetypes.EdgeCalls,
			SourceFile: s.file, Line: s.line,
			Origin: basetypes.OriginSpeculative,
			Meta: map[string]any{
				basetypes.MetaSpeculative:    true,
				basetypes.MetaSynthetic:      true,
				basetypes.MetaResolverReason: basetypes.ResolverReasonSpeculativeDispatch,
				basetypes.MetaSynthesizedBy:  "speculative-dispatch",
				basetypes.MetaProvenance:     "heuristic",
				basetypes.MetaCandidateCount: s.n,
				basetypes.MetaDynKey:         s.key,
			},
		}); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

func findByName(ctx context.Context, g graph_store.ContextReader, name string) ([]*basetypes.Node, error) {
	var out []*basetypes.Node
	nodes, err := graph_store.ReadNodesByNameStrict(ctx, g, name)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n != nil && n.Name == name {
			out = append(out, n)
		}
	}
	return out, nil
}

func isSpeculativeUnresolvedTarget(to string) bool {
	targetNode := basetypes.ParseToNode(to)
	if targetNode.Name == "" {
		return false
	}
	return !targetNode.IsResolved
}
