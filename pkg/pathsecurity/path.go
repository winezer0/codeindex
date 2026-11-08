// Package pathsecurity provides shared filesystem path normalization and
// root-boundary checks for read-only audit components.
package pathsecurity

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// IsPermissionError reports whether an error means that Windows denied
// inspection of a reparse point or directory entry.
func IsPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		strings.Contains(strings.ToLower(err.Error()), "access is denied")
}

// Absolute returns a cleaned absolute path. Slash-separated input is accepted
// on every platform so callers can use one path representation at boundaries.
func Absolute(path string) (string, error) {
	path = filepath.FromSlash(path)
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absolute), nil
}

// ResolveExisting resolves symlinks for an existing path. If Windows denies
// reparse-point inspection, lexical normalization is returned so read-only
// operations remain usable in sandboxed environments.
func ResolveExisting(path string) (string, error) {
	absolute, err := Absolute(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err == nil {
		return filepath.Clean(resolved), nil
	}
	if IsPermissionError(err) {
		return absolute, nil
	}
	return "", err
}

// IsWithin reports whether candidate is root itself or a descendant of root.
func IsWithin(root, candidate string) bool {
	root, err := Absolute(root)
	if err != nil {
		return false
	}
	candidate, err = Absolute(candidate)
	if err != nil {
		return false
	}
	relative, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return relative == "." ||
		(relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

// ResolveWithin resolves root and candidate, then checks physical and lexical
// containment. It is intended for existing files and directories.
func ResolveWithin(root, candidate string) (string, string, error) {
	rootAbsolute, err := Absolute(root)
	if err != nil {
		return "", "", fmt.Errorf("resolve root: %w", err)
	}
	candidate = filepath.FromSlash(candidate)
	candidateAbsolute, err := Absolute(candidate)
	if err != nil {
		return "", "", fmt.Errorf("resolve candidate: %w", err)
	}
	if !filepath.IsAbs(candidate) {
		candidateAbsolute, err = Absolute(filepath.Join(rootAbsolute, candidate))
		if err != nil {
			return "", "", fmt.Errorf("resolve candidate: %w", err)
		}
	}
	if !IsWithin(rootAbsolute, candidateAbsolute) {
		return "", "", fmt.Errorf("path escapes root")
	}
	resolvedRoot, err := ResolveExisting(rootAbsolute)
	if err != nil {
		return "", "", fmt.Errorf("resolve root: %w", err)
	}
	resolvedCandidate, err := ResolveExisting(candidateAbsolute)
	if err != nil {
		return "", "", fmt.Errorf("resolve candidate: %w", err)
	}
	if !IsWithin(resolvedRoot, resolvedCandidate) {
		return "", "", fmt.Errorf("path escapes root")
	}
	return resolvedRoot, resolvedCandidate, nil
}
