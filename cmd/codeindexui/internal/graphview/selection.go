package graphview

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// NodeKindSelected adapts the shared graph presentation contract.
func NodeKindSelected(node *Node, kinds []string) bool {
	if node == nil || len(kinds) == 0 {
		return node != nil
	}
	for _, kind := range kinds {
		if strings.EqualFold(strings.TrimSpace(kind), node.Kind) {
			return true
		}
	}
	return false
}

// UnresolvedBoundaryNode creates a view-only endpoint for an UNRS edge. It
// deliberately does not represent a persisted graph node or a resolved target.
func UnresolvedBoundaryNode(edge *Relation) *Node {
	if edge == nil || !basetypes.IsUnresolvedTarget(edge.To) {
		return nil
	}
	target := basetypes.ToNodeFromID(edge.To)
	return &Node{
		ID: edge.To, Name: "UNRS: " + unresolvedTargetLabel(target), QualName: edge.To,
		Kind: "unresolved_target", Language: target.Language, ViewOnly: true,
	}
}

// unresolvedTargetLabel returns a readable label without exposing the
// canonical UNRS identity as a duplicate display prefix.
func unresolvedTargetLabel(target basetypes.ToNode) string {
	var candidates []string
	if target.NodeKind == basetypes.KindModule {
		candidates = []string{target.PkgName, target.QualName, target.Name}
	} else {
		candidates = []string{target.SymbolName(), target.QualName, target.Name, target.PkgName}
	}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate != "" && !strings.HasPrefix(candidate, basetypes.UnresolvedNodePrefix+"::") {
			return candidate
		}
	}
	if target.FilePath != "" {
		if target.StartLine > 0 {
			return fmt.Sprintf("%s:%d", target.FilePath, target.StartLine)
		}
		return target.FilePath
	}
	return "unresolved target"
}

// MatchesScope adapts the shared graph presentation contract.
func MatchesScope(node *Node, scope toolscontract.ScopeFilter) bool {
	if node == nil {
		return false
	}
	return (scope.WorkspaceID == "" || node.WorkspaceID == scope.WorkspaceID) &&
		(scope.RepoPrefix == "" || node.RepoPrefix == scope.RepoPrefix) &&
		(scope.ProjectID == "" || node.ProjectID == scope.ProjectID) &&
		(scope.ScopeID == "" || node.ScopeID == scope.ScopeID)
}

// MatchesPackage adapts the shared graph presentation contract.
func MatchesPackage(node *Node, packages []string) bool {
	return node != nil && MatchesPackageName(node.Package, packages)
}

// MatchesPackageName applies the shared HTTP display filter to either node projection.
func MatchesPackageName(name string, packages []string) bool {
	if len(packages) == 0 {
		return true
	}
	haystack := strings.ToLower(name)
	for _, packageName := range packages {
		if strings.Contains(haystack, strings.ToLower(packageName)) {
			return true
		}
	}
	return false
}
