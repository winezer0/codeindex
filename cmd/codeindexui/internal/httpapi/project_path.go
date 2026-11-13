package httpapi

import (
	"errors"
	"path/filepath"

	"github.com/winezer0/codeindex/pkg/pathsecurity"
	"github.com/winezer0/parser/basetypes"
)

// ErrProjectNotLoaded defines the shared HTTP contract.
var ErrProjectNotLoaded = errors.New("open a project first")

// ProjectGraphPath validates a graph-relative path without requiring the source file to exist.
func ProjectGraphPath(root, name string) string {
	normalized := basetypes.NormalizePhysicalPath(name)
	relative := filepath.FromSlash(normalized)
	if normalized == "" || filepath.IsAbs(relative) {
		return ""
	}
	candidate := filepath.Join(root, relative)
	if !pathsecurity.IsWithin(root, candidate) {
		return ""
	}
	return normalized
}

// ProjectFile resolves a graph path while preventing traversal outside root.
func ProjectFile(root, name string) string {
	_, candidate, err := pathsecurity.ResolveWithin(root, basetypes.NormalizePhysicalPath(name))
	if err != nil {
		return ""
	}
	return candidate
}
