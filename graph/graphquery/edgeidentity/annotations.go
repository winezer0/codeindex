package edgeidentity

import (
	"maps"
	"slices"

	"github.com/winezer0/parser/basetypes"
)

// MetaResolverReasons retains supporting explanations on query-local merged evidence.
const MetaResolverReasons = "query_resolver_reasons"

// annotationField identifies the small contract of query explanation fields.
func annotationField(key string) bool {
	return key == basetypes.MetaResolverReason || key == basetypes.MetaSemanticSource ||
		key == basetypes.MetaModuleRoot || key == basetypes.MetaWorkspaceRoot ||
		key == basetypes.MetaSemanticSources || key == MetaResolverReasons
}

// annotation recognizes only well-formed explanation values, never arbitrary unknown metadata.
func annotation(key string, value any) bool {
	switch key {
	case basetypes.MetaResolverReason, basetypes.MetaSemanticSource, basetypes.MetaModuleRoot, basetypes.MetaWorkspaceRoot:
		_, ok := value.(string)
		return ok
	case MetaResolverReasons, basetypes.MetaSemanticSources:
		_, ok := stringValues(value)
		return ok
	default:
		return false
	}
}

// stringValues accepts in-memory and JSON-decoded string collections without coercion.
func stringValues(value any) ([]string, bool) {
	switch values := value.(type) {
	case []string:
		return values, true
	case []any:
		result := make([]string, 0, len(values))
		for _, item := range values {
			text, ok := item.(string)
			if !ok {
				return nil, false
			}
			result = append(result, text)
		}
		return result, true
	default:
		return nil, false
	}
}

// annotationValues reads one explanation collection and its scalar representative.
func annotationValues(meta map[string]any, scalar, plural string) []string {
	values, _ := stringValues(meta[plural])
	result := slices.Clone(values)
	if value, ok := meta[scalar].(string); ok && value != "" {
		result = append(result, value)
	}
	return result
}

// MergeAnnotations unions supporting explanations without changing either source map.
func MergeAnnotations(left, right map[string]any) map[string]any {
	merged := maps.Clone(left)
	for _, fields := range [][2]string{
		{basetypes.MetaResolverReason, MetaResolverReasons},
		{basetypes.MetaSemanticSource, basetypes.MetaSemanticSources},
	} {
		values := append(annotationValues(left, fields[0], fields[1]), annotationValues(right, fields[0], fields[1])...)
		slices.Sort(values)
		values = slices.Compact(values)
		if len(values) == 0 {
			continue
		}
		if merged == nil {
			merged = make(map[string]any)
		}
		if value, exists := merged[fields[0]]; !exists || annotation(fields[0], value) {
			merged[fields[0]] = values[0]
		}
		if len(values) > 1 {
			if value, exists := merged[fields[1]]; !exists || annotation(fields[1], value) {
				merged[fields[1]] = values
			}
		}
	}
	return merged
}

// Merge preserves the representative location and unions query-local annotations.
func Merge(left, right *basetypes.Edge) *basetypes.Edge {
	merged := *left
	merged.Meta = MergeAnnotations(left.Meta, right.Meta)
	merged.Vias = basetypes.MergeVias(left.Vias, right.Vias)
	return &merged
}
