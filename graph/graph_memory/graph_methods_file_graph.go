package graph_memory

import (
	"context"

	"github.com/winezer0/parser/basetypes"
)

// GetFileSubGraph 返回文件中的全部节点及其去重后的相邻边；文件不存在时返回空结果。
func (g *Graph) GetFileSubGraphContext(ctx context.Context, filePath string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	if filePath == "" {
		return nil, nil, nil
	}
	nodes := g.getFileNodes(filePath)
	if len(nodes) == 0 {
		return nil, nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	outByID := g.getOutEdgesByNodeIDs(ids)
	inByID := g.getInEdgesByNodeIDs(ids)
	type edgeKey struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}
	seen := make(map[edgeKey]struct{}, 2*len(ids))
	edges := make([]*basetypes.Edge, 0, 2*len(ids))
	add := func(e *basetypes.Edge) {
		if e == nil {
			return
		}
		k := edgeKey{from: e.From, to: e.To, kind: e.Kind}
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		edges = append(edges, e)
	}
	for _, id := range ids {
		for _, e := range outByID[id] {
			add(e)
		}
		for _, e := range inByID[id] {
			add(e)
		}
	}
	return nodes, edges, contextErr(ctx)
}
