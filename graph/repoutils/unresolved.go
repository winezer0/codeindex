// Package repoutils provides utility functions for repository prefix handling,
// including unresolved target identification and repo prefix extraction.
package repoutils

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// ParseUnresolvedTarget parses a canonical unresolved ID with an optional repository prefix.
func ParseUnresolvedTarget(id string) (basetypes.ToNode, bool) {
	canonical := id
	if !basetypes.IsCanonicalUnresolvedTarget(canonical) {
		idx := strings.Index(id, "::"+basetypes.UnresolvedNodePrefix)
		if idx <= 0 {
			return basetypes.ToNode{}, false
		}
		canonical = id[idx+2:]
	}
	if !basetypes.IsCanonicalUnresolvedTarget(canonical) {
		return basetypes.ToNode{}, false
	}
	return basetypes.ToNodeFromID(canonical), true
}

// IsUnresolvedTarget reports whether the given node ID is a canonical unresolved placeholder.
func IsUnresolvedTarget(id string) bool {
	_, ok := ParseUnresolvedTarget(id)
	return ok
}

// IsUnresolvedEdgeTarget also accounts for historical repository-prefixed endpoints.
func IsUnresolvedEdgeTarget(edge *basetypes.Edge) bool {
	if edge == nil {
		return false
	}
	return edge.HasUnresolvedTarget() ||
		(!strings.HasPrefix(edge.To, basetypes.UnresolvedNodePrefix) &&
			strings.Contains(edge.To, "::"+basetypes.UnresolvedNodePrefix) && IsUnresolvedTarget(edge.To))
}

// UnresolvedName extracts the original symbol name from an unresolved target ID.
// Unified-format IDs are parsed via ParseUnifiedNodeID and converted to a downstream
// routing string.
func UnresolvedName(id string) string {
	if target, ok := ParseUnresolvedTarget(id); ok {
		return effectiveUnresolvedName(target)
	}
	return ""
}

// effectiveUnresolvedName converts a unified-format unresolved target ID into a downstream routing string.
func effectiveUnresolvedName(tn basetypes.ToNode) string {
	// Field access: return the field name directly
	if tn.NodeKind == basetypes.KindField {
		return tn.Name
	}
	// Method call
	if tn.NodeKind == basetypes.KindMethod {
		name := tn.Method
		if name == "" {
			name = tn.Name
		}
		if tn.TypeName != "" && tn.TypeName != "*" {
			return basetypes.ToNode{NodeKind: tn.NodeKind, TypeName: tn.TypeName, Method: name, PkgName: tn.PkgName, Language: tn.Language}.ToNodeID()
		}
		if tn.PkgName != "" {
			// Package-qualified external call (extractor stores importPath in PkgName)
			return basetypes.ToNode{NodeKind: tn.NodeKind, Method: name, PkgName: tn.PkgName, Language: tn.Language}.ToNodeID()
		}
		return "*." + name
	}
	// Function call with external package qualifier
	if tn.NodeKind == basetypes.KindFunction && tn.PkgName != "" {
		if tn.Name != "" {
			return basetypes.ToNode{NodeKind: tn.NodeKind, Name: tn.Name, PkgName: tn.PkgName, Language: tn.Language}.ToNodeID()
		}
		return basetypes.ToNode{NodeKind: tn.NodeKind, PkgName: tn.PkgName, Language: tn.Language}.ToNodeID()
	}
	// Default: use the symbol name
	if tn.Name != "" {
		return tn.Name
	}
	return ""
}
