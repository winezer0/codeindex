package flowhttp

import (
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func filterFlowPathsClassifications(paths []flowPath, classifications []string) []flowPath {
	if len(classifications) == 0 {
		return paths
	}
	allowed := make(map[string]struct{}, len(classifications))
	for _, classification := range classifications {
		allowed[strings.TrimSpace(classification)] = struct{}{}
	}
	filtered := make([]flowPath, 0, len(paths))
	for _, path := range paths {
		if _, ok := allowed[path.Classification]; ok {
			filtered = append(filtered, path)
		}
	}
	return filtered
}

func normalizeFlowPathClassifications(classifications []string) []string {
	result := make([]string, 0, len(classifications))
	seen := make(map[string]struct{}, len(classifications))
	for _, classification := range classifications {
		classification = strings.TrimSpace(classification)
		if classification != basetypes.ValueProofVerified && classification != basetypes.ValueProofCandidate {
			continue
		}
		if _, ok := seen[classification]; ok {
			continue
		}
		seen[classification] = struct{}{}
		result = append(result, classification)
	}
	return result
}

func filterFlowResultScope(result flowResult, scope toolscontract.ScopeFilter) flowResult {
	result.Paths = filterFlowPathsScope(result.Paths, scope)
	refreshFlowCounts(&result)
	return result
}

func filterFlowSearchScope(result SearchResponse, scope toolscontract.ScopeFilter) SearchResponse {
	result.Paths = filterFlowPathsScope(result.Paths, scope)
	result.DataPaths = filterFlowPathsScope(result.DataPaths, scope)
	refreshSearchCounts(&result)
	return result
}

func filterFlowPathsScope(paths []flowPath, scope toolscontract.ScopeFilter) []flowPath {
	if scope.WorkspaceID == "" && scope.RepoPrefix == "" && scope.ProjectID == "" && scope.ScopeID == "" {
		return paths
	}
	filtered := make([]flowPath, 0, len(paths))
	for _, path := range paths {
		if flowPathInScope(path, scope) {
			filtered = append(filtered, path)
		}
	}
	return filtered
}

func flowPathInScope(path flowPath, scope toolscontract.ScopeFilter) bool {
	nodes := make(map[string]*graphview.Node, len(path.Nodes))
	for _, node := range path.Nodes {
		if node == nil || !graphview.MatchesScope(node, scope) {
			return false
		}
		nodes[node.ID] = node
	}
	for _, edge := range path.Edges {
		if edge == nil || !graphview.MatchesScope(nodes[edge.From], scope) || !graphview.MatchesScope(nodes[edge.To], scope) {
			return false
		}
	}
	return true
}
