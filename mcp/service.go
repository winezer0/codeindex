package mcp

import (
	"errors"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/others/dataflow"
	"github.com/winezer0/parser/basetypes"
)

var (
	// ErrNilStore 表示 MCP 服务未绑定 graph store。
	ErrNilStore = errors.New("nil graph store")
	// ErrEmptyQuery 表示查询参数为空。
	ErrEmptyQuery = errors.New("empty query")
	// ErrNodeNotFound 表示无法解析目标节点。
	ErrNodeNotFound = errors.New("node not found")
)

const (
	defaultLimit    = 20
	defaultMaxEdges = 80
	defaultMaxDepth = 6
)

// Service 提供基于数据库图产物的 MCP 技能核心实现。
type Service struct {
	store graph_store.Reader
	flow  *dataflow.Engine
}

// NewService 创建 MCP 查询服务。
//
// 入参：
//   - store：已完成索引后的图数据库或内存图产物。
//
// 返回值：
//   - *Service：可用于执行 P0 MCP 查询技能的服务对象。
//   - error：store 为空时返回错误。
func NewService(store graph_store.Reader) (*Service, error) {
	if store == nil {
		return nil, ErrNilStore
	}
	return &Service{
		store: store,
		flow:  dataflow.New(store),
	}, nil
}

func nodeInfo(n *basetypes.Node) NodeInfo {
	if n == nil {
		return NodeInfo{}
	}
	return NodeInfo{
		ID:          n.ID,
		Kind:        n.Kind,
		Name:        n.Name,
		QualName:    n.QualName,
		FilePath:    n.FilePath,
		StartLine:   n.StartLine,
		EndLine:     n.EndLine,
		Language:    n.Language,
		RepoPrefix:  n.RepoPrefix,
		WorkspaceID: n.WorkspaceID,
		ProjectID:   n.ProjectID,
	}
}

func edgeInfo(e *basetypes.Edge) EdgeInfo {
	if e == nil {
		return EdgeInfo{}
	}
	return EdgeInfo{
		From:       e.From,
		To:         e.To,
		Kind:       e.Kind,
		SourceFile: e.SourceFile,
		Line:       e.Line,
		Origin:     e.Origin,
		Tier:       e.ResolutionTier(),
		Via:        e.Via,
	}
}

func edgeInfos(edges []*basetypes.Edge, limit int, kinds map[basetypes.EdgeKind]bool) []EdgeInfo {
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	out := make([]EdgeInfo, 0, min(len(edges), limit))
	for _, e := range edges {
		if e == nil {
			continue
		}
		if len(kinds) > 0 && !kinds[e.Kind] {
			continue
		}
		out = append(out, edgeInfo(e))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func edgeKindSet(kinds []basetypes.EdgeKind) map[basetypes.EdgeKind]bool {
	if len(kinds) == 0 {
		return nil
	}
	out := make(map[basetypes.EdgeKind]bool, len(kinds))
	for _, k := range kinds {
		if k != "" {
			out[k] = true
		}
	}
	return out
}

func nodeKindSet(kinds []basetypes.NodeKind) map[basetypes.NodeKind]bool {
	if len(kinds) == 0 {
		return nil
	}
	out := make(map[basetypes.NodeKind]bool, len(kinds))
	for _, k := range kinds {
		if k != "" {
			out[k] = true
		}
	}
	return out
}

func (s *Service) resolveNode(query string) (*basetypes.Node, error) {
	if query == "" {
		return nil, ErrEmptyQuery
	}
	if n := s.store.GetNode(query); n != nil {
		return n, nil
	}
	if n := s.store.GetNodeByQualName(query); n != nil {
		return n, nil
	}
	if nodes := s.store.FindNodesByName(query); len(nodes) > 0 {
		sortNodes(nodes)
		return nodes[0], nil
	}
	if nodes := s.store.FindNodesByNameContaining(query, 1); len(nodes) > 0 {
		return nodes[0], nil
	}
	return nil, ErrNodeNotFound
}

func sortNodes(nodes []*basetypes.Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i] == nil || nodes[j] == nil {
			return nodes[j] != nil
		}
		return nodes[i].ID < nodes[j].ID
	})
}

func clampLimit(limit int) int {
	if limit <= 0 {
		return defaultLimit
	}
	return limit
}

func clampDepth(depth int) int {
	if depth <= 0 {
		return defaultMaxDepth
	}
	return depth
}
