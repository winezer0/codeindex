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

// NodeTypes returns normalized declaration parameter type facts.
func NodeTypes(node *basetypes.Node) []string {
	if node == nil || node.Meta == nil {
		return nil
	}
	switch values := node.Meta[basetypes.MetaParamTypes].(type) {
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

// Evaluate returns conflict only when both sides provide incompatible facts.
func Evaluate(expected, actual []string) basetypes.EvidenceVerdict {
	if len(expected) == 0 || len(actual) == 0 {
		return basetypes.EvidenceUnknown
	}
	if len(expected) != len(actual) {
		return basetypes.EvidenceConflict
	}
	complete := true
	for index, wanted := range expected {
		got := strings.TrimSpace(actual[index])
		wanted = strings.TrimSpace(wanted)
		if got == "" || wanted == "" {
			complete = false
			continue
		}
		if normalize(wanted) == normalize(got) {
			continue
		}
		if strings.Contains(wanted, ".") && strings.HasPrefix(wanted, "io.") {
			complete = false
			continue
		}
		return basetypes.EvidenceConflict
	}
	if complete {
		return basetypes.EvidenceMatch
	}
	return basetypes.EvidenceUnknown
}

// EvaluateLanguage excludes only proven contradictions under the language's conversion rules.
// Java inheritance, boxing, null and array covariance need more than unequal spellings.
func EvaluateLanguage(language string, expected, actual []string) basetypes.EvidenceVerdict {
	if language != basetypes.LanguageJava {
		return Evaluate(expected, actual)
	}
	if len(expected) == 0 || len(expected) != len(actual) {
		return basetypes.EvidenceUnknown
	}
	complete := true
	for i, wanted := range expected {
		wanted, got := strings.TrimSpace(wanted), strings.TrimSpace(actual[i])
		if wanted == "" || got == "" || got == "null" {
			complete = false
			continue
		}
		if wanted == got {
			continue
		}
		// A statically non-array expression cannot be passed to a fixed array parameter.
		// Generic spellings remain unknown rather than implying an array dimension.
		if strings.HasSuffix(wanted, "[]") && !strings.Contains(got, "[") && !strings.ContainsAny(got, "<>?") {
			return basetypes.EvidenceConflict
		}
		complete = false
	}
	if complete {
		return basetypes.EvidenceMatch
	}
	return basetypes.EvidenceUnknown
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
