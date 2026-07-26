package mcp

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/entrypoints"
	"github.com/winezer0/parser/basetypes"
)

var deadCodeNodeKinds = []basetypes.NodeKind{
	basetypes.KindFunction,
	basetypes.KindMethod,
}

var deadCodeIncomingKinds = map[basetypes.NodeKind][]basetypes.EdgeKind{
	basetypes.KindFunction: {basetypes.EdgeCalls},
	basetypes.KindMethod:   {basetypes.EdgeCalls},
}

// FindEntrypoints 查找框架运行时或 Go main 函数触发的代码入口。
//
// 入参：
//   - req：仓库范围、是否包含测试代码和结果数量限制。
//
// 返回值：
//   - FindEntrypointsResult：按节点 ID 稳定排序的入口点和图证据。
//   - error：当前实现不产生运行时错误，保留以统一 MCP 调用约定。
func (s *Service) FindEntrypoints(req FindEntrypointsRequest) (FindEntrypointsResult, error) {
	limit := clampLimit(req.Limit)
	findings := make([]EntrypointFinding, 0, limit)
	for _, kind := range deadCodeNodeKinds {
		for node := range s.store.NodesByKind(kind) {
			if !entrypointAllowed(node, req) {
				continue
			}
			kinds := entrypointKinds(node)
			if len(kinds) == 0 {
				continue
			}
			findings = append(findings, EntrypointFinding{
				Node:     nodeInfo(node),
				Kinds:    kinds,
				Evidence: entrypointEvidence(s.store.GetInEdges(node.ID)),
			})
		}
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Node.ID < findings[j].Node.ID })
	if len(findings) > limit {
		findings = findings[:limit]
	}
	return FindEntrypointsResult{Findings: findings}, nil
}

// DeadCodeCandidates 查找没有有效调用入边的函数和方法候选。
//
// 入参：
//   - req：仓库范围、是否包含测试代码和结果数量限制。
//
// 返回值：
//   - DeadCodeCandidatesResult：已排除入口点后的结构性死代码候选。
//   - error：当前实现不产生运行时错误，保留以统一 MCP 调用约定。
func (s *Service) DeadCodeCandidates(req DeadCodeCandidatesRequest) (DeadCodeCandidatesResult, error) {
	limit := clampLimit(req.Limit)
	candidates := make([]DeadCodeCandidate, 0, limit)
	for _, node := range deadCodeCandidates(s.store) {
		if !deadCodeAllowed(s.store, node, req) {
			continue
		}
		candidates = append(candidates, DeadCodeCandidate{
			Node:   nodeInfo(node),
			Reason: "no incoming call edges",
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Node.ID < candidates[j].Node.ID })
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return DeadCodeCandidatesResult{Candidates: candidates}, nil
}

func deadCodeCandidates(store graph_store.Reader) []*basetypes.Node {
	if optimized, ok := store.(graph_store.DeadCodeCandidator); ok {
		return optimized.DeadCodeCandidates(deadCodeNodeKinds, deadCodeIncomingKinds)
	}
	return deadCodeFallback(store)
}

func deadCodeFallback(store graph_store.Reader) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, kind := range deadCodeNodeKinds {
		for node := range store.NodesByKind(kind) {
			if node != nil && !hasIncomingCall(store.GetInEdges(node.ID)) {
				out = append(out, node)
			}
		}
	}
	return out
}

func entrypointAllowed(node *basetypes.Node, req FindEntrypointsRequest) bool {
	return nodeAllowed(node, req.RepoPrefix, nil) && (req.IncludeTests || !isTestNode(node))
}

func deadCodeAllowed(store graph_store.Reader, node *basetypes.Node, req DeadCodeCandidatesRequest) bool {
	if !entrypointAllowed(node, FindEntrypointsRequest(req)) || len(entrypointKinds(node)) > 0 {
		return false
	}
	return len(entrypointEvidence(store.GetInEdges(node.ID))) == 0
}

func entrypointKinds(node *basetypes.Node) []string {
	kinds := entrypoints.EntryPointKinds(node)
	if node != nil && node.Kind == basetypes.KindFunction && node.Language == "go" && node.Name == "main" {
		kinds = append(kinds, "go:main")
	}
	return uniqueStrings(kinds)
}

func entrypointEvidence(edges []*basetypes.Edge) []EdgeInfo {
	out := make([]EdgeInfo, 0, len(edges))
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeFrameworkEntry {
			out = append(out, edgeInfo(edge))
		}
	}
	return out
}

func hasIncomingCall(edges []*basetypes.Edge) bool {
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls {
			return true
		}
	}
	return false
}

func isTestNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	return strings.HasSuffix(node.FilePath, "_test.go") || strings.HasPrefix(node.Name, "Test")
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}
