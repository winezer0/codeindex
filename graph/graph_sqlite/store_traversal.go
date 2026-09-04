package graph_sqlite

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SQLite Store 实现文件子图读取能力。
var _ graph_store.ContextFileSubGraphReader = (*Store)(nil)

// GetFileSubGraph 返回文件中的全部节点及其去重后的相邻边；文件不存在时返回空结果。
func (s *Store) GetFileSubGraphContext(ctx context.Context, filePath string) ([]*basetypes.Node, []*basetypes.Edge, error) {
	if err := contextErr(ctx); err != nil {
		return nil, nil, err
	}
	if filePath == "" {
		return nil, nil, nil
	}
	nodes, err := s.GetFileNodesContext(ctx, filePath)
	if err != nil {
		return nil, nil, err
	}
	if len(nodes) == 0 {
		return nil, nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	outByID, err := s.GetOutEdgesByNodeIDsContext(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	inByID, err := s.GetInEdgesByNodeIDsContext(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	type travEdgeKey struct {
		from string
		to   string
		kind basetypes.EdgeKind
	}
	seen := make(map[travEdgeKey]struct{}, 2*len(ids))
	edges := make([]*basetypes.Edge, 0, 2*len(ids))
	add := func(e *basetypes.Edge) {
		if e == nil {
			return
		}
		k := travEdgeKey{from: e.From, to: e.To, kind: e.Kind}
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
