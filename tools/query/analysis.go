package query

import (
	"context"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/separser/entrypoints"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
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
//   - toolscontract.FindEntrypointsResult：按节点 ID 稳定排序的入口点和图证据。
//   - error：当前实现不产生运行时错误，保留以统一调用约定。
func (s *Service) FindEntrypoints(ctx context.Context, req toolscontract.FindEntrypointsRequest) (toolscontract.FindEntrypointsResult, error) {
	limit := clampLimit(req.Limit)
	budget := positiveOrDefault(req.ScanBudget, defaultScanBudget)
	findings := make([]toolscontract.EntrypointFinding, 0, limit)
	scanned := 0
	filter := requestScopeFilter(req.WorkspaceID, req.RepositoryID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	nodes, err := readScopedNodes(ctx, s.store, deadCodeNodeKinds, filter)
	if err != nil {
		return toolscontract.FindEntrypointsResult{}, err
	}
	for _, node := range nodes {
		if scanned >= budget {
			return toolscontract.FindEntrypointsResult{Findings: findings, ScannedNodes: scanned, Truncated: true, TruncationReason: truncationScanBudget}, nil
		}
		scanned++
		if !entrypointAllowed(node, filter, req.IncludeTests) {
			continue
		}
		kinds := entrypointKinds(node)
		if len(kinds) == 0 {
			continue
		}
		edges, err := readInEdges(ctx, s.store, node.ID)
		if err != nil {
			return toolscontract.FindEntrypointsResult{}, err
		}
		edges, err = filterEdgesByScope(ctx, s.store, edges, filter)
		if err != nil {
			return toolscontract.FindEntrypointsResult{}, err
		}
		findings = append(findings, toolscontract.EntrypointFinding{
			Node:     nodeInfo(node),
			Kinds:    kinds,
			Evidence: entrypointEvidence(edges),
		})
	}
	sort.SliceStable(findings, func(i, j int) bool { return findings[i].Node.ID < findings[j].Node.ID })
	truncated := len(findings) > limit
	if truncated {
		findings = findings[:limit]
	}
	result := toolscontract.FindEntrypointsResult{Findings: findings, ScannedNodes: scanned}
	if truncated {
		result.Truncated = true
		result.TruncationReason = truncationLimit
	}
	return result, nil
}

// DeadCodeCandidates 查找没有有效调用入边的函数和方法候选。
//
// 入参：
//   - req：仓库范围、是否包含测试代码和结果数量限制。
//
// 返回值：
//   - toolscontract.DeadCodeCandidatesResult：已排除入口点后的结构性死代码候选。
//   - error：当前实现不产生运行时错误，保留以统一调用约定。
func (s *Service) DeadCodeCandidates(ctx context.Context, req toolscontract.DeadCodeCandidatesRequest) (toolscontract.DeadCodeCandidatesResult, error) {
	limit := clampLimit(req.Limit)
	candidates := make([]toolscontract.DeadCodeCandidate, 0, limit)
	scanned := 0
	nodes, err := deadCodeCandidates(ctx, s.store)
	if err != nil {
		return toolscontract.DeadCodeCandidatesResult{}, err
	}
	for _, node := range nodes {
		scanned++
		allowed, err := deadCodeAllowed(ctx, s.store, node, req)
		if err != nil {
			return toolscontract.DeadCodeCandidatesResult{}, err
		}
		if !allowed {
			continue
		}
		candidates = append(candidates, toolscontract.DeadCodeCandidate{
			Node:   nodeInfo(node),
			Reason: "no incoming call edges",
		})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Node.ID < candidates[j].Node.ID })
	truncated := len(candidates) > limit
	if truncated {
		candidates = candidates[:limit]
	}
	result := toolscontract.DeadCodeCandidatesResult{Candidates: candidates, ScannedNodes: scanned}
	if truncated {
		result.Truncated = true
		result.TruncationReason = truncationLimit
	}
	return result, nil
}

func deadCodeCandidates(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	if optimized, ok := store.(graph_store.ContextDeadCodeCandidator); ok {
		return optimized.DeadCodeCandidatesContext(ctx, deadCodeNodeKinds, deadCodeIncomingKinds)
	}
	return deadCodeFallback(ctx, store)
}

func deadCodeFallback(ctx context.Context, store graph_store.ContextReader) ([]*basetypes.Node, error) {
	out := make([]*basetypes.Node, 0)
	for _, kind := range deadCodeNodeKinds {
		nodes, err := readNodesByKind(ctx, store, kind)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			inEdges, err := readInEdges(ctx, store, node.ID)
			if err != nil {
				return nil, err
			}
			if node != nil && !hasIncomingCall(inEdges) {
				out = append(out, node)
			}
		}
	}
	return out, nil
}

func entrypointAllowed(node *basetypes.Node, filter toolscontract.ScopeFilter, includeTests bool) bool {
	return nodeMatchesScopeFilter(node, filter) && (includeTests || !isTestNode(node))
}

func deadCodeAllowed(ctx context.Context, store graph_store.ContextReader, node *basetypes.Node, req toolscontract.DeadCodeCandidatesRequest) (bool, error) {
	filter := requestScopeFilter(req.WorkspaceID, req.RepositoryID, req.RepoPrefix, req.ProjectID, req.ScopeID, req.Package, req.Language)
	if !entrypointAllowed(node, filter, req.IncludeTests) || len(entrypointKinds(node)) > 0 {
		return false, nil
	}
	edges, err := readInEdges(ctx, store, node.ID)
	if err != nil {
		return false, err
	}
	edges, err = filterEdgesByScope(ctx, store, edges, filter)
	if err != nil {
		return false, err
	}
	return len(entrypointEvidence(edges)) == 0, nil
}

func entrypointKinds(node *basetypes.Node) []string {
	kinds := entrypoints.EntryPointKinds(node)
	if node != nil && node.Kind == basetypes.KindFunction && node.Language == "go" && node.Name == "main" {
		kinds = append(kinds, "go:main")
	}
	return uniqueStrings(kinds)
}

func entrypointEvidence(edges []*basetypes.Edge) []toolscontract.EdgeInfo {
	out := make([]toolscontract.EdgeInfo, 0, len(edges))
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

// isTestNode detects test code by file naming conventions across multiple languages.
func isTestNode(node *basetypes.Node) bool {
	if node == nil {
		return false
	}
	if excludes.IsTestPath(node.FilePath) {
		return true
	}
	name := node.Name
	switch {
	// Go test symbols are test code even when their file has a normal name.
	case node.Language == "go" && (strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Example")):
		return true
	case node.Language == "python" && strings.HasPrefix(name, "test_"):
		return true
	// Rust: #[cfg(test)] module convention
	case node.Language == "rust" && strings.HasPrefix(name, "test_"):
		return true
	}
	return false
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
