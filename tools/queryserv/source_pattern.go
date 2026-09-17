package queryserv

import (
	"path"
	"strings"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// matchingSourceNodes includes local values tagged with their producer call.
func matchingSourceNodes(nodes []*basetypes.Node, patterns []string, filter toolscontract.ScopeFilter, limit int, tracker *queryBudgetTracker) []*basetypes.Node {
	out := make([]*basetypes.Node, 0)
	for _, node := range nodes {
		if !tracker.allowNode() {
			break
		}
		if !nodeMatchesScopeFilter(node, filter) || !matchesAnySource(node, patterns) {
			continue
		}
		out = append(out, node)
		if len(out) >= limit {
			tracker.stats.truncate(toolscontract.TruncationReasonLimit)
			break
		}
	}
	sortNodes(out)
	return out
}

func matchesAnySource(node *basetypes.Node, patterns []string) bool {
	direct := matchesAny(node, patterns)
	if direct || node == nil || node.Meta == nil {
		return direct
	}
	callee, _ := node.Meta[basetypes.MetaCalleeTarget].(string)
	producer := basetypes.ToNodeFromID(callee).SymbolName()
	for _, pattern := range patterns {
		if patternMatchesValue(pattern, producer) {
			return true
		}
	}
	return false
}

func patternMatchesValue(pattern, value string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || value == "" {
		return false
	}
	if value == pattern {
		return true
	}
	matched, _ := path.Match(pattern, value)
	return matched
}
