package queryserv

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	callTargetUnique     = "unique"
	callTargetAmbiguous  = "ambiguous"
	callTargetUnresolved = "unresolved"
	callTargetIncomplete = "incomplete"
)

// ErrInvalidCallLocation identifies invalid source navigation input.
var ErrInvalidCallLocation = errors.New("expected a repository-relative file, a positive line and an optional nonnegative column")

// CallTargets resolves local declarations from exact source call locations.
func (s *Service) CallTargets(ctx context.Context, location toolscontract.CallLocation, scope toolscontract.ScopeFilter) (toolscontract.CallTargetsResult, error) {
	location.File = path.Clean(strings.ReplaceAll(strings.TrimSpace(location.File), "\\", "/"))
	if location.Line <= 0 || location.Column < 0 || location.File == "." || !filepath.IsLocal(location.File) || strings.Contains(location.File, ":") {
		return toolscontract.CallTargetsResult{}, ErrInvalidCallLocation
	}
	summary, err := s.GetFileSummary(ctx, toolscontract.FileSummaryRequest{
		FilePath: location.File, WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID,
		RepoPrefix: scope.RepoPrefix, ScopeID: scope.ScopeID, Package: scope.Package, Language: scope.Language,
	})
	if err != nil {
		return toolscontract.CallTargetsResult{}, err
	}
	matches := callEdgesAt(summary.Calls, location)
	ids := make([]string, 0, len(matches))
	for _, edge := range matches {
		ids = append(ids, edge.To)
	}
	var nodes []toolscontract.NodeInfo
	if len(ids) > 0 {
		scope.Package = ""
		result, err := s.GetNodes(ctx, toolscontract.NodeBatchRequest{IDs: ids, Scope: scope})
		if err != nil {
			return toolscontract.CallTargetsResult{}, err
		}
		nodes = result.Nodes
	}
	return describeCallTargets(matches, nodes, summary.Truncated), nil
}

// callEdgesAt retains separate call occurrences on the same line.
func callEdgesAt(edges []toolscontract.EdgeInfo, location toolscontract.CallLocation) []toolscontract.EdgeInfo {
	var result []toolscontract.EdgeInfo
	for _, edge := range edges {
		if filepath.ToSlash(edge.SourceFile) == location.File && edge.Line == location.Line &&
			(location.Column == 0 || edge.SourceCol == location.Column) {
			result = append(result, edge)
		}
	}
	return result
}

// describeCallTargets preserves source occurrences and distinguishes incomplete results.
func describeCallTargets(edges []toolscontract.EdgeInfo, nodes []toolscontract.NodeInfo, truncated bool) toolscontract.CallTargetsResult {
	byID := make(map[string]toolscontract.NodeInfo, len(nodes))
	for _, node := range nodes {
		byID[node.ID] = node
	}
	response := toolscontract.CallTargetsResult{State: callTargetUnresolved, Targets: []toolscontract.CallTarget{}}
	seen := make(map[toolscontract.CallTarget]bool)
	unresolved := false
	for _, edge := range edges {
		node := byID[edge.To]
		if node.FilePath == "" || node.StartLine <= 0 {
			unresolved = true
			continue
		}
		target := toolscontract.CallTarget{
			Call:       toolscontract.CallLocation{File: filepath.ToSlash(edge.SourceFile), Line: edge.Line, Column: edge.SourceCol},
			Definition: toolscontract.CallLocation{File: filepath.ToSlash(node.FilePath), Line: node.StartLine, Column: node.StartCol},
			Symbol:     node.QualName,
		}
		if !seen[target] {
			seen[target] = true
			response.Targets = append(response.Targets, target)
		}
	}
	switch {
	case truncated || unresolved && len(response.Targets) > 0:
		response.State = callTargetIncomplete
	case len(response.Targets) > 1:
		response.State = callTargetAmbiguous
	case len(response.Targets) == 1:
		response.State = callTargetUnique
	}
	return response
}
