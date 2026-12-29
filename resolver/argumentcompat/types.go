// Package argumentcompat adapts parser-owned callable argument evidence to graph candidates.
package argumentcompat

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
)

// EdgeTypes restores actual argument type facts from a call edge.
func EdgeTypes(edge *basetypes.Edge) []string { return callshape.FromEdge(edge).ArgumentTypes }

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
	return callshape.Evaluate(basetypes.LanguageGo, expected, actual)
}

// EvaluateLanguage reuses the authoritative parser-owned conversion evidence rules.
func EvaluateLanguage(language string, expected, actual []string) basetypes.EvidenceVerdict {
	return callshape.Evaluate(language, expected, actual)
}
