package language

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
	langimports "github.com/winezer0/parser/languages/langutils/imports"
)

// ResolveRustCodeUnit maps a Rust file to its crate or module code unit.
func ResolveRustCodeUnit(node *basetypes.Node) (string, string) {
	filePath := rustFilePath(node)
	base := path.Base(filePath)
	if base == "lib.rs" || base == "main.rs" {
		return basetypes.CodeUnitKindCrate, path.Dir(filePath)
	}
	if base == "mod.rs" {
		return basetypes.CodeUnitKindModule, path.Dir(filePath)
	}
	return basetypes.CodeUnitKindModule, rustSourceModulePath(filePath)
}

// ResolveRustCrateIdentity builds the canonical crate identity for a Rust node.
func ResolveRustCrateIdentity(node *basetypes.Node) string {
	if node == nil || node.Language != basetypes.LanguageRust || node.ScopeID == "" {
		return ""
	}
	filePath := rustFilePath(node)
	if filePath == "." || filePath == "" {
		return ""
	}
	crateRoot := RustCrateRoot(filePath)
	if crateRoot == "" {
		return ""
	}
	targetID := rustTargetIdentity(node)
	if state := rustTargetIdentityState(node); state != "" {
		if state != basetypes.RustCrateTargetResolved || targetID == "" {
			return ""
		}
	}
	moduleID := rustModuleID(node)
	if targetID != "" {
		moduleID = targetID
	}
	parts := []string{node.ScopeID, node.ProjectID, langimports.CodeUnitLanguageFamily(node.Language), basetypes.CodeUnitKindCrate, moduleID, crateRoot}
	return strings.Join(parts, "\x00")
}

func rustTargetIdentity(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	identity, _ := node.Meta[basetypes.MetaRustTargetID].(string)
	return strings.TrimSpace(identity)
}

func rustTargetIdentityState(node *basetypes.Node) basetypes.RustCrateTargetState {
	if node == nil || node.Meta == nil {
		return ""
	}
	state, _ := node.Meta[basetypes.MetaRustTargetState].(string)
	return basetypes.RustCrateTargetState(strings.TrimSpace(state))
}

// RustCrateRoot returns the workspace-relative source root for a Rust crate.
func RustCrateRoot(logicalPath string) string {
	parts := strings.Split(strings.Trim(rustPath(logicalPath), "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	for index, part := range parts {
		if part == "src" {
			return strings.Join(parts[:index+1], "/")
		}
	}
	return parts[0]
}

// ResolveRustAccessRoot resolves a parser marker against a Rust module path.
func ResolveRustAccessRoot(node *basetypes.Node, logicalPath, root string) string {
	current := rustPath(logicalPath)
	if path.Base(rustFilePath(node)) == "mod.rs" {
		current = path.Dir(rustFilePath(node))
	}
	switch {
	case root == basetypes.AccessRootCurrentModule:
		return current
	case root == basetypes.AccessRootParentModule:
		return path.Dir(current)
	case strings.HasPrefix(root, basetypes.AccessRootCratePrefix):
		crateRelative := strings.TrimPrefix(root, basetypes.AccessRootCratePrefix)
		first, _, _ := strings.Cut(strings.Trim(current, "/"), "/")
		return path.Join(first, crateRelative)
	case strings.HasPrefix(root, basetypes.AccessRootCurrentPrefix):
		return path.Join(current, strings.TrimPrefix(root, basetypes.AccessRootCurrentPrefix))
	case strings.HasPrefix(root, basetypes.AccessRootParentPrefix):
		return path.Join(path.Dir(current), strings.TrimPrefix(root, basetypes.AccessRootParentPrefix))
	default:
		return root
	}
}

func rustFilePath(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return rustPath(node.FilePath)
}

func rustPath(value string) string {
	return path.Clean(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"))
}

func rustSourceModulePath(filePath string) string {
	return strings.TrimSuffix(rustPath(filePath), path.Ext(rustPath(filePath)))
}

func rustModuleID(node *basetypes.Node) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	moduleID, _ := node.Meta[basetypes.MetaModuleName].(string)
	return strings.TrimSpace(moduleID)
}
