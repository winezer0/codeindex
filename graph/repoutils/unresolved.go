// Package repoutils provides utility functions for repository prefix handling,
// including unresolved target identification and repo prefix extraction.
package repoutils

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// IsUnresolvedTarget reports whether the given node ID is an unresolved placeholder.
// It supports the unified format `UNRS::[kind]::...`, the bare format `UNRS::<name>`,
// and the multi-repo composite format `<repoPrefix>::UNRS::...`.
func IsUnresolvedTarget(id string) bool {
	return strings.HasPrefix(id, basetypes.UnresolvedNodePrefix) ||
		strings.Contains(id, "::"+string(basetypes.UnresolvedNodePrefix))
}

// UnresolvedName extracts the original symbol name from an unresolved target ID.
// Unified-format IDs are parsed via ParseUnifiedNodeID and converted to a downstream
// routing string; bare UNRS::<name> returns <name> directly.
func UnresolvedName(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnresolvedNodePrefix)); idx >= 0 {
		return effectiveUnresolvedName(id[idx+len("::"+string(basetypes.UnresolvedNodePrefix)):])
	}
	if strings.HasPrefix(id, string(basetypes.UnresolvedNodePrefix)) {
		return effectiveUnresolvedName(id)
	}
	return ""
}

// effectiveUnresolvedName converts a unified-format unresolved target ID into a
// downstream routing string, or extracts the name from a bare UNRS::<name>
// (for backward compatibility with existing data).
func effectiveUnresolvedName(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == "" && tn.Name == "" {
		// Non-unified format (e.g. UNRS::key1 in existing data); strip the prefix directly
		return strings.TrimPrefix(id, "UNRS::")
	}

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

	// Import reference
	if tn.NodeKind == basetypes.KindImport && tn.PkgName != "" {
		return basetypes.ToNode{NodeKind: tn.NodeKind, PkgName: tn.PkgName, Language: tn.Language}.ToNodeID()
	}

	// Default: use the symbol name
	if tn.Name != "" {
		return tn.Name
	}
	return ""
}

// UnresolvedRepoPrefix extracts the repository prefix from an unresolved target ID.
// It returns an empty string for bare format, and the prefix portion for multi-repo composite format.
func UnresolvedRepoPrefix(id string) string {
	if idx := strings.Index(id, "::"+string(basetypes.UnresolvedNodePrefix)); idx >= 0 {
		return id[:idx]
	}
	return ""
}
