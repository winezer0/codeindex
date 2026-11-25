package codeanchor

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// pathVariants returns de-duplicated normalized repository and filesystem paths.
func pathVariants(filePath, sourceRoot string) []string {
	normalized := basetypes.NormalizePhysicalPath(filePath)
	if normalized == "" {
		return nil
	}
	values := []string{normalized}
	if sourceRoot != "" {
		root := filepath.Clean(sourceRoot)
		if filepath.IsAbs(filepath.FromSlash(normalized)) {
			if relative, err := filepath.Rel(root, filepath.FromSlash(normalized)); err == nil {
				values = append(values, basetypes.NormalizePhysicalPath(relative))
			}
		} else {
			values = append(values, basetypes.NormalizePhysicalPath(filepath.Join(root, filepath.FromSlash(normalized))))
		}
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// filterScope removes nodes outside the requested graph scope.
func filterScope(nodes []*toolscontract.NodeInfo, request ResolveRequest) []*toolscontract.NodeInfo {
	result := make([]*toolscontract.NodeInfo, 0, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		if request.WorkspaceID != "" && node.WorkspaceID != request.WorkspaceID || request.RepoPrefix != "" && node.RepoPrefix != request.RepoPrefix || request.ProjectID != "" && node.ProjectID != request.ProjectID {
			continue
		}
		if request.ScopeID != "" && node.ScopeID != request.ScopeID {
			continue
		}
		result = append(result, node)
	}
	return result
}

// ambiguousScope reports path collisions that cannot be resolved without a scope.
func ambiguousScope(nodes []*toolscontract.NodeInfo, request ResolveRequest) bool {
	if request.ScopeID != "" {
		return false
	}
	seen := make(map[string]struct{})
	for _, node := range nodes {
		key := strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID}, "\x00")
		seen[key] = struct{}{}
	}
	return len(seen) > 1
}

// normalizeRange applies project defaults to an input range.
func normalizeRange(input SourceRange) SourceRange {
	input.FilePath = basetypes.NormalizePhysicalPath(input.FilePath)
	if input.StartLine < 1 {
		input.StartLine = 0
	}
	if input.EndLine < input.StartLine {
		input.EndLine = input.StartLine
	}
	if input.StartCol < 0 {
		input.StartCol = 0
	}
	if input.EndCol < 0 {
		input.EndCol = 0
	}
	return input
}
