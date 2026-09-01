package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

func edgeArgTypes(edge *basetypes.Edge) []string {
	if edge == nil || edge.Meta == nil {
		return nil
	}
	switch values := edge.Meta[basetypes.MetaArgTypes].(type) {
	case []string:
		return values
	case []any:
		result := make([]string, len(values))
		for i, value := range values {
			result[i], _ = value.(string)
		}
		return result
	default:
		return nil
	}
}

func hasArgTypeEvidence(edge *basetypes.Edge) bool {
	for _, value := range edgeArgTypes(edge) {
		if strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// apiParamTypesCompatible rejects only a proven type conflict. Unknown or
// interface-shaped arguments remain compatible so AST parsing never overclaims.
func apiParamTypesCompatible(expected, actual []string) bool {
	if len(expected) == 0 || len(actual) == 0 || len(expected) != len(actual) {
		return len(actual) == 0 || len(expected) == 0
	}
	for i, want := range expected {
		got := strings.TrimSpace(actual[i])
		if got == "" || want == "" || normalizeAPIType(want) == normalizeAPIType(got) {
			continue
		}
		if strings.Contains(want, ".") && strings.HasPrefix(want, "io.") {
			continue
		}
		return false
	}
	return true
}

func normalizeAPIType(value string) string {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "*")
	if value == "uint8" {
		return "byte"
	}
	if value == "int32" {
		return "rune"
	}
	return value
}
