package query

import "github.com/winezer0/codeindex/parser/basetypes"

// SubGraph 预算受限遍历产出的子图。
// 最小实现：Nodes/Edges/Truncated。后续可扩展 EpistemicBoundary（认知边界）等增强字段。
type SubGraph struct {
	Nodes     []*basetypes.Node
	Edges     []*basetypes.Edge
	Truncated bool
}

// WalkDirection 遍历方向。
type WalkDirection int

const (
	WalkForward  WalkDirection = iota // 沿出边（From→To）
	WalkBackward                      // 沿入边（To→From）
)

// WalkOptions 遍历预算与边过滤。
type WalkOptions struct {
	MaxDepth  int                  // 最大 BFS 深度，0 表示仅起点
	MaxNodes  int                  // 节点数上限，0 表示不限制
	EdgeKinds []basetypes.EdgeKind // 仅遍历这些边类型；空表示不过滤
}
