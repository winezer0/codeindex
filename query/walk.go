package query

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// WalkBudgeted 从 start 出发按 direction 做预算受限 BFS，产出 SubGraph。
// 按 opts.EdgeKinds 过滤边类型；opts.MaxDepth 限定深度；opts.MaxNodes 限定节点数。
// 起点不存在返回 ErrNodeNotFound。
func WalkBudgeted(g graph_store.Store, start string, direction WalkDirection, opts WalkOptions) (*SubGraph, error) {
	startNode := g.GetNode(start)
	if startNode == nil {
		return nil, &NodeNotFoundError{Query: start}
	}

	sg := &SubGraph{Nodes: []*basetypes.Node{startNode}}
	visited := map[string]bool{start: true}
	frontier := []string{start}

	for depth := 0; depth < opts.MaxDepth && len(frontier) > 0; depth++ {
		var next []string
		for _, id := range frontier {
			var adj []*basetypes.Edge
			if direction == WalkForward {
				adj = g.GetOutEdges(id)
			} else {
				adj = g.GetInEdges(id)
			}
			for _, e := range adj {
				if !edgeKindAllowed(e.Kind, opts.EdgeKinds) {
					continue
				}
				sg.Edges = append(sg.Edges, e)
				neighbor := e.To
				if direction == WalkBackward {
					neighbor = e.From
				}
				if visited[neighbor] {
					continue
				}
				visited[neighbor] = true
				if n := g.GetNode(neighbor); n != nil {
					sg.Nodes = append(sg.Nodes, n)
				}
				next = append(next, neighbor)
				if opts.MaxNodes > 0 && len(sg.Nodes) >= opts.MaxNodes {
					sg.Truncated = true
					return sg, nil
				}
			}
		}
		frontier = next
	}
	return sg, nil
}

// edgeKindAllowed 判断 kind 是否在允许集合内；空集合表示不过滤。
func edgeKindAllowed(kind basetypes.EdgeKind, allowed []basetypes.EdgeKind) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, k := range allowed {
		if kind == k {
			return true
		}
	}
	return false
}

// findPaths BFS 从 start 到 target 的所有简单路径（深度受限）。
// 返回每条路径的节点序列与边序列。用于调用链/污染链重建。
func findPaths(g graph_store.Store, start, target string, opts WalkOptions) ([]*SubGraph, error) {
	startNode := g.GetNode(start)
	if startNode == nil {
		return nil, &NodeNotFoundError{Query: start}
	}
	if g.GetNode(target) == nil {
		return nil, &NodeNotFoundError{Query: target}
	}

	var results []*SubGraph
	type frame struct {
		nodeID string
		nodes  []*basetypes.Node
		edges  []*basetypes.Edge
		seen   map[string]bool
	}
	queue := []frame{{nodeID: start, nodes: []*basetypes.Node{startNode}, seen: map[string]bool{start: true}}}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if len(cur.nodes)-1 >= opts.MaxDepth {
			continue
		}
		adj := g.GetOutEdges(cur.nodeID)
		for _, e := range adj {
			if !edgeKindAllowed(e.Kind, opts.EdgeKinds) {
				continue
			}
			nextID := e.To
			if cur.seen[nextID] {
				continue
			}
			nextNode := g.GetNode(nextID)
			if nextNode == nil {
				continue
			}
			newNodes := append(copyNodes(cur.nodes), nextNode)
			newEdges := append(copyEdges(cur.edges), e)
			if nextID == target {
				results = append(results, &SubGraph{Nodes: newNodes, Edges: newEdges})
				if opts.MaxNodes > 0 && len(results) >= opts.MaxNodes {
					return results, nil
				}
				continue
			}
			newSeen := copySeen(cur.seen)
			newSeen[nextID] = true
			queue = append(queue, frame{nodeID: nextID, nodes: newNodes, edges: newEdges, seen: newSeen})
		}
	}
	return results, nil
}

func copyNodes(in []*basetypes.Node) []*basetypes.Node {
	out := make([]*basetypes.Node, len(in))
	copy(out, in)
	return out
}

func copyEdges(in []*basetypes.Edge) []*basetypes.Edge {
	out := make([]*basetypes.Edge, len(in))
	copy(out, in)
	return out
}

func copySeen(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in)+1)
	for k, v := range in {
		out[k] = v
	}
	return out
}
