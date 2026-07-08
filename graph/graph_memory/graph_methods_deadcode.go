package graph_memory

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// DeadCodeCandidates 内存实现：筛选疑似死代码节点
// 遍历指定类型节点，过滤掉存在合法入边的节点，最终得到无有效引用的死代码候选节点
// 内存端采用全量遍历+边过滤逻辑；磁盘后端可通过单条查询批量筛选，避免加载完整入边数据
func (g *Graph) DeadCodeCandidates(allowedNodeKinds []basetypes.NodeKind, allowedInEdgeKinds map[basetypes.NodeKind][]basetypes.EdgeKind) []*basetypes.Node {
	if len(allowedNodeKinds) == 0 {
		return nil
	}
	// Build a per-kind set so the inner loop can match against a map
	// instead of re-scanning the allowlist slice for every edge.
	allowedSet := make(map[basetypes.NodeKind]map[basetypes.EdgeKind]struct{}, len(allowedNodeKinds))
	for _, k := range allowedNodeKinds {
		set := make(map[basetypes.EdgeKind]struct{}, len(allowedInEdgeKinds[k]))
		for _, ek := range allowedInEdgeKinds[k] {
			set[ek] = struct{}{}
		}
		allowedSet[k] = set
	}

	var out []*basetypes.Node
	for _, k := range allowedNodeKinds {
		allowed, hasAllow := allowedSet[k]
		anyKindCounts := !hasAllow || len(allowed) == 0
		for n := range g.NodesByKind(k) {
			if n == nil {
				continue
			}
			incoming := g.GetInEdges(n.ID)
			dead := true
			for _, e := range incoming {
				if e == nil {
					continue
				}
				if anyKindCounts {
					dead = false
					break
				}
				if _, ok := allowed[e.Kind]; ok {
					dead = false
					break
				}
			}
			if dead {
				out = append(out, n)
			}
		}
	}
	return out
}
