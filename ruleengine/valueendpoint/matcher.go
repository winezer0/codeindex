package valueendpoint

import (
	"regexp"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

// MatchNodePattern matches one NODE-mode pattern against stable node names.
func MatchNodePattern(node *toolscontract.NodeInfo, pattern string) bool {
	if node == nil || strings.TrimSpace(pattern) == "" {
		return false
	}
	values := []string{node.ID, node.Name, node.QualName}
	if !strings.ContainsAny(pattern, `\\.^$*+?()[]{}|`) {
		for _, value := range values {
			if value == pattern || strings.HasSuffix(value, "."+pattern) || strings.HasSuffix(value, "/"+pattern) {
				return true
			}
		}
		return false
	}
	expression, err := regexp.Compile(pattern)
	if err == nil {
		for _, value := range values {
			if expression.MatchString(value) {
				return true
			}
		}
		return false
	}
	want := canonicalNodePattern(pattern)
	for _, value := range values {
		value = canonicalNodePattern(value)
		if value == want || strings.HasSuffix(value, "."+want) || strings.HasSuffix(value, "/"+want) {
			return true
		}
	}
	return false
}

func canonicalNodePattern(value string) string {
	return strings.Trim(strings.NewReplacer("(*", "", "(", "", ")", "", "*", "").Replace(strings.TrimSpace(value)), ".")
}
