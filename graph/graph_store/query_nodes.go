package graph_store

import (
	"slices"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// NodeQueryLess defines the canonical workspace/repository/project/language/ID catalog order.
func NodeQueryLess(left, right *basetypes.Node) bool {
	l := [5]string{left.WorkspaceID, left.RepoPrefix, left.ProjectID, left.Language, left.ID}
	r := [5]string{right.WorkspaceID, right.RepoPrefix, right.ProjectID, right.Language, right.ID}
	return slices.Compare(l[:], r[:]) < 0
}

// NodeQueryLessFor ranks text matches before the canonical identity order, matching SQL pushdown.
func NodeQueryLessFor(query NodeQuery, left, right *basetypes.Node) bool {
	text := strings.ToLower(strings.TrimSpace(query.Text))
	if text != "" {
		leftRank, rightRank := nodeTextRank(left, text), nodeTextRank(right, text)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
	}
	return NodeQueryLess(left, right)
}

// nodeTextRank preserves exact names, exact qualified names, prefixes and file matches in that order.
func nodeTextRank(node *basetypes.Node, text string) int {
	name, qualified := strings.ToLower(node.Name), strings.ToLower(node.QualName)
	switch {
	case name == text:
		return 0
	case qualified == text:
		return 1
	case strings.HasPrefix(name, text):
		return 2
	case strings.HasPrefix(qualified, text):
		return 3
	case strings.Contains(strings.ToLower(node.FilePath), text):
		return 4
	default:
		return 5
	}
}

// NodeMatchesQuery applies reference storage filters before pagination.
// Identity and file paths remain exact where the query contract requires exact matching.
func NodeMatchesQuery(node *basetypes.Node, query NodeQuery) bool {
	if node == nil || !nodeMatchesQueryText(node, query.Text) {
		return false
	}
	if len(query.Names) > 0 && !slices.Contains(query.Names, node.Name) ||
		len(query.QualNames) > 0 && !slices.Contains(query.QualNames, node.QualName) {
		return false
	}
	if !matchesQueryString(string(node.Kind), query.Kinds) || !matchesQueryString(node.Language, query.Languages) || !matchesQueryPackage(node.PkgName, query.Packages) {
		return false
	}
	return matchesQueryString(node.RepoPrefix, query.RepoPrefixes) && matchesQueryString(node.WorkspaceID, query.WorkspaceIDs) &&
		matchesQueryString(node.ProjectID, query.ProjectIDs) && matchesQueryString(node.ScopeID, query.ScopeIDs) &&
		(len(query.UnitIDs) == 0 || node.UnitID != "" && slices.Contains(query.UnitIDs, node.UnitID)) && matchesQueryFile(node.FilePath, query.FilePaths)
}

// nodeMatchesQueryText applies the same literal substring alternatives as the SQL filter.
func nodeMatchesQueryText(node *basetypes.Node, text string) bool {
	if text == "" {
		return true
	}
	text = strings.ToLower(text)
	for _, value := range []string{node.ID, node.Name, node.QualName, node.FilePath} {
		if strings.Contains(strings.ToLower(value), text) {
			return true
		}
	}
	return false
}

// matchesQueryString retains case-insensitive matching for catalog scope and kind filters.
func matchesQueryString(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if strings.ToLower(value) == strings.ToLower(candidate) {
			return true
		}
	}
	return false
}

// matchesQueryPackage treats nonempty normalized package terms as fuzzy alternatives.
func matchesQueryPackage(value string, allowed []string) bool {
	filtered := false
	for _, candidate := range allowed {
		term := strings.ToLower(strings.TrimSpace(candidate))
		if term == "" {
			continue
		}
		filtered = true
		if strings.Contains(strings.ToLower(value), term) {
			return true
		}
	}
	return !filtered
}

// matchesQueryFile normalizes separators while preserving case-sensitive path identity.
func matchesQueryFile(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	value = strings.ReplaceAll(value, `\`, "/")
	for _, candidate := range allowed {
		if value == strings.ReplaceAll(candidate, `\`, "/") {
			return true
		}
	}
	return false
}
