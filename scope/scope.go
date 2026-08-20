// Package scope defines the canonical identity and location contracts used by codeindex.
package scope

import (
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	identityVersion = "v3"
	// IdentityVersion is the persisted scope identity contract version.
	IdentityVersion = 3
	base32Encoding  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
)

// CodeScope identifies one physical project in a workspace.
type CodeScope struct {
	IdentityVersion int
	WorkspaceID     string
	RepositoryID    string
	RepoPrefix      string
	ProjectID       string
	ScopeID         string
}

// RepositoryScope identifies one repository within a workspace. RepoPrefix is
// display metadata; repository operations use the two stable identity fields.
type RepositoryScope struct {
	WorkspaceID  string
	RepositoryID string
	RepoPrefix   string
}

// ValidateRepositoryScope verifies the stable repository identity tuple.
func ValidateRepositoryScope(value RepositoryScope) error {
	if strings.TrimSpace(value.WorkspaceID) == "" {
		return errors.New("workspace ID is required")
	}
	if strings.TrimSpace(value.RepositoryID) == "" {
		return errors.New("repository ID is required")
	}
	return nil
}

// CodeLocation identifies a source location within a code scope.
type CodeLocation struct {
	Scope    CodeScope
	PkgName  string
	FilePath string
}

// ScopeFilter selects scopes using exact-match fields. Empty fields are unrestricted.
type ScopeFilter struct {
	WorkspaceID  string
	RepositoryID string
	RepoPrefix   string
	ProjectID    string
	Package      string
	Language     string
}

// BuildRepositoryID returns the explicit repository ID or a deterministic root-derived ID.
func BuildRepositoryID(workspaceID, repoRoot, explicitID string) (string, error) {
	if explicitID != "" {
		return normalizeID(explicitID, "repository")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return "", errors.New("repository root is required")
	}
	canonicalRoot := canonicalInputPath(repoRoot)
	if runtime.GOOS == "windows" {
		canonicalRoot = strings.ToLower(filepath.ToSlash(canonicalRoot))
	}
	return "r_" + digestBase32(identityVersion, workspaceID, canonicalRoot, 10), nil
}

// BuildScopeID returns a compact deterministic identity for a project scope.
func BuildScopeID(workspaceID, repositoryID, projectID string) (string, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return "", errors.New("workspace ID is required")
	}
	if strings.TrimSpace(repositoryID) == "" {
		return "", errors.New("repository ID is required")
	}
	if err := ValidateProjectID(projectID); err != nil {
		return "", err
	}
	return "s_" + digestBase32(identityVersion, workspaceID, repositoryID, projectID, 12), nil
}

// ValidateCodeScope verifies the persisted identity tuple and its deterministic ScopeID.
func ValidateCodeScope(value CodeScope) error {
	if value.IdentityVersion == 0 {
		value.IdentityVersion = IdentityVersion
	}
	if value.IdentityVersion != IdentityVersion {
		return fmt.Errorf("unsupported scope identity version %d", value.IdentityVersion)
	}
	expected, err := BuildScopeID(value.WorkspaceID, value.RepositoryID, value.ProjectID)
	if err != nil {
		return err
	}
	if value.ScopeID != expected {
		return fmt.Errorf("scope ID %q does not match identity tuple, want %q", value.ScopeID, expected)
	}
	return nil
}

// ProjectID returns the normalized repository-relative project root.
func ProjectID(repoRoot, projectRoot string) (string, error) {
	rel, err := relativePathWithin(repoRoot, projectRoot)
	if err != nil {
		return "", fmt.Errorf("compute project relative path: %w", err)
	}
	if rel == "" || rel == "." {
		return ".", nil
	}
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("project root %q is outside repository root %q", projectRoot, repoRoot)
	}
	if err := ValidateProjectID(rel); err != nil {
		return "", err
	}
	return rel, nil
}

// RepositoryFilePath returns a canonical repository-relative source path.
func RepositoryFilePath(repoRoot, filePath string) (string, error) {
	if strings.TrimSpace(repoRoot) == "" || strings.TrimSpace(filePath) == "" {
		return "", errors.New("repository root and file path are required")
	}
	rel, err := relativePathWithin(repoRoot, filePath)
	if err != nil {
		return "", fmt.Errorf("compute file relative path: %w", err)
	}
	if rel == "" || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("file path %q is outside repository root %q", filePath, repoRoot)
	}
	return rel, nil
}

// NormalizeRepositoryPath canonicalizes a path already expressed relative to a repository.
func NormalizeRepositoryPath(filePath string) (string, error) {
	if strings.TrimSpace(filePath) == "" {
		return "", errors.New("repository-relative file path is required")
	}
	if isAbsolutePathLike(filePath) {
		return "", fmt.Errorf("file path %q is not repository-relative", filePath)
	}
	path, err := normalizeRelativePath(filePath)
	if err != nil {
		return "", fmt.Errorf("file path %q is not repository-relative: %w", filePath, err)
	}
	if path == "." {
		return "", fmt.Errorf("file path %q is not repository-relative", filePath)
	}
	return path, nil
}

// ValidateProjectID validates the stable project identity contract.
func ValidateProjectID(projectID string) error {
	if projectID == "." {
		return nil
	}
	if projectID == "" || isAbsolutePathLike(projectID) || strings.HasSuffix(projectID, "/") || strings.HasSuffix(projectID, "\\") {
		return errors.New("project ID must be a non-empty relative path")
	}
	if projectID != normalizeUnicode(projectID) || strings.Contains(projectID, "\\") {
		return errors.New("project ID must use normalized slash-separated path segments")
	}
	for _, part := range strings.Split(projectID, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("project ID contains invalid path segment %q", part)
		}
	}
	return nil
}

func normalizeID(value, kind string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\x00\r\n") {
		return "", fmt.Errorf("%s ID is invalid", kind)
	}
	return value, nil
}

func normalizeRelativePath(value string) (string, error) {
	value = normalizeUnicode(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "\\", "/")
	if value == "" || strings.HasPrefix(value, "/") {
		return "", errors.New("absolute or empty path")
	}
	parts := strings.Split(value, "/")
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			return "", errors.New("parent path segment is not allowed")
		default:
			clean = append(clean, normalizeUnicode(part))
		}
	}
	if len(clean) == 0 {
		return ".", nil
	}
	return strings.Join(clean, "/"), nil
}

func normalizeUnicode(value string) string {
	if !utf8.ValidString(value) {
		return value
	}
	value = norm.NFKC.String(value)
	var b strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) {
			return value
		}
		b.WriteRune(r)
	}
	return b.String()
}

// canonicalInputPath resolves symlinks/junctions when the path exists and
// otherwise returns an absolute cleaned path. Identity construction must use
// the same physical root for aliases while still supporting pre-index paths.
func canonicalInputPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	abs, err := filepath.Abs(value)
	if err == nil {
		value = abs
	}
	if resolved, err := filepath.EvalSymlinks(value); err == nil {
		value = resolved
	}
	return filepath.Clean(value)
}

func relativePathWithin(rootPath, targetPath string) (string, error) {
	root := canonicalInputPath(rootPath)
	target := canonicalInputPath(targetPath)
	if root == "" || target == "" {
		return "", errors.New("root and target paths are required")
	}
	rel, err := filepath.Rel(root, target)
	if err == nil {
		if normalized, normalizeErr := normalizeRelativePath(rel); normalizeErr == nil {
			return normalized, nil
		}
	}
	if runtime.GOOS == "windows" {
		if normalized, ok := caseInsensitiveRelative(root, target); ok {
			return normalized, nil
		}
	}
	return "", fmt.Errorf("target %q is outside root %q", targetPath, rootPath)
}

func caseInsensitiveRelative(root, target string) (string, bool) {
	root = filepath.ToSlash(filepath.Clean(root))
	target = filepath.ToSlash(filepath.Clean(target))
	rootVolume := filepath.ToSlash(filepath.VolumeName(root))
	targetVolume := filepath.ToSlash(filepath.VolumeName(target))
	if !strings.EqualFold(rootVolume, targetVolume) {
		return "", false
	}
	rootParts := pathParts(strings.TrimPrefix(root, rootVolume))
	targetParts := pathParts(strings.TrimPrefix(target, targetVolume))
	if len(targetParts) < len(rootParts) {
		return "", false
	}
	for i := range rootParts {
		if !strings.EqualFold(rootParts[i], targetParts[i]) {
			return "", false
		}
	}
	if len(targetParts) == len(rootParts) {
		return ".", true
	}
	return strings.Join(targetParts[len(rootParts):], "/"), true
}

func pathParts(value string) []string {
	parts := strings.Split(strings.Trim(value, "/"), "/")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func isAbsolutePathLike(value string) bool {
	value = strings.TrimSpace(value)
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
		return true
	}
	if len(value) >= 3 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':' && (value[2] == '/' || value[2] == '\\') {
		return true
	}
	return strings.HasPrefix(strings.ReplaceAll(value, "\\", "/"), "//")
}

func digestBase32(parts ...any) string {
	s := strings.Builder{}
	for _, part := range parts[:len(parts)-1] {
		value := fmt.Sprint(part)
		s.WriteString(fmt.Sprintf("%d:", len(value)))
		s.WriteString(value)
	}
	sum := sha256.Sum256([]byte(s.String()))
	length, _ := parts[len(parts)-1].(int)
	return base32.NewEncoding(base32Encoding).WithPadding(base32.NoPadding).EncodeToString(sum[:])[:length]
}
