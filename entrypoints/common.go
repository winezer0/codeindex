package entrypoints

import (
	"slices"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

func stamp(n *basetypes.Node, kind string) bool {
	if n == nil || kind == "" {
		return false
	}
	if n.Meta == nil {
		n.Meta = map[string]any{}
	}

	kinds := metaKinds(n.Meta[MetaEntryKinds], "")
	if hasKind(kinds, kind) {
		return false
	}
	if current := EntryPointKind(n); current != "" && !hasKind(kinds, current) {
		kinds = append([]string{current}, kinds...)
	}
	if len(kinds) == 0 {
		n.Meta[MetaEntryKind] = kind
	}
	kinds = append(kinds, kind)
	n.Meta[MetaEntryKinds] = kinds
	return true
}

func metaKinds(raw any, fallback string) []string {
	var out []string
	switch v := raw.(type) {
	case []string:
		out = append(out, v...)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case string:
		if v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 && fallback != "" {
		out = append(out, fallback)
	}
	return dedupeStrings(out)
}

func dedupeStrings(values []string) []string {
	out := values[:0]
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func hasKind(kinds []string, kind string) bool {
	return slices.Contains(kinds, kind)
}

func isFnOrMethod(k basetypes.NodeKind) bool {
	return k == basetypes.KindFunction || k == basetypes.KindMethod
}

func supportsLang(lang string, allowed ...string) bool {
	return slices.Contains(allowed, lang)
}

func pathSegments(relPath string) []string {
	if relPath == "." || relPath == "" {
		return nil
	}
	return strings.Split(relPath, "/")
}

func segmentIndex(segs []string, name string) int {
	for i, seg := range segs {
		if seg == name {
			return i
		}
	}
	return -1
}
