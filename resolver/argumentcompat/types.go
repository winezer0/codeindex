// Package argumentcompat evaluates callable argument-type evidence.
package argumentcompat

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// EdgeTypes returns normalized argument type facts from a call edge.
func EdgeTypes(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	switch values := edge.Meta[basetypes.MetaArgTypes].(type) {
	case []string:
		return values
	case []any:
		result := make([]string, len(values))
		for index, value := range values {
			result[index], _ = value.(string)
		}
		return result
	default:
		return nil
	}
}

// HasEvidence reports whether an edge carries at least one known argument type.
func HasEvidence(edge *basetypes.Edge) bool {
	for _, value := range EdgeTypes(edge) {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// Compatible rejects only proven argument-type conflicts.
func Compatible(expected, actual []string) bool {
	if len(expected) == 0 || len(actual) == 0 || len(expected) != len(actual) {
		return len(actual) == 0 || len(expected) == 0
	}
	for index, wanted := range expected {
		got := strings.TrimSpace(actual[index])
		if got == "" || wanted == "" || normalize(wanted) == normalize(got) {
			continue
		}
		if strings.Contains(wanted, ".") && strings.HasPrefix(wanted, "io.") {
			continue
		}
		return false
	}
	return true
}

// normalize removes representation-only Go type differences.
func normalize(value string) string {
	value = strings.TrimPrefix(strings.TrimSpace(value), "*")
	switch value {
	case "uint8":
		return "byte"
	case "int32":
		return "rune"
	default:
		return value
	}
}
