package graph_sqlite

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// SQLite Store 实现文件子图读取能力。
var _ graph_store.FileSubGraphReader = (*Store)(nil)

// GetFileSubGraph 返回文件中的全部节点及其去重后的相邻边；文件不存在时返回空结果。
func (s *Store) GetFileSubGraph(filePath string) ([]*basetypes.Node, []*basetypes.Edge) {
	if filePath == "" {
		return nil, nil
	}
	nodes := s.getFileNodes(filePath)
	if len(nodes) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n != nil && n.ID != "" {
			ids = append(ids, n.ID)
		}
	}
	outByID := s.getOutEdgesByNodeIDs(ids)
	inByID := s.getInEdgesByNodeIDs(ids)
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
	return nodes, edges
}
