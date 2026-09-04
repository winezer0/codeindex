// Package file provides root-confined repository file operations.
package fileops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	defaultReadLines = 400
	defaultListLimit = 200
	defaultMaxBytes  = 4 << 20
)

var (
	ErrRootRequired = errors.New("file service: repository root is required")
	ErrPathDenied   = errors.New("file service: path is outside repository root")
	ErrNotAllowed   = errors.New("file service: path is outside allowed inventory")
)

// Config configures a root-confined repository file service.
type Config struct {
	RepoRoot     string
	MaxReadLines int
	MaxListLimit int
	MaxFileBytes int64
}

// Service performs bounded read-only repository operations.
type Service struct {
	root         string
	maxReadLines int
	maxListLimit int
	maxFileBytes int64
}

// New creates a file service rooted at the configured repository directory.
func New(config Config) (*Service, error) {
	if strings.TrimSpace(config.RepoRoot) == "" {
		return nil, ErrRootRequired
	}
	abs, err := filepath.Abs(config.RepoRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("file service: repository root is not a directory: %s", config.RepoRoot)
	}
	return &Service{
		root:         filepath.Clean(abs),
		maxReadLines: positiveOr(config.MaxReadLines, defaultReadLines),
		maxListLimit: positiveOr(config.MaxListLimit, defaultListLimit),
		maxFileBytes: positiveInt64Or(config.MaxFileBytes, defaultMaxBytes),
	}, nil
}

// ReadFile reads a bounded line range from one allowed source file.
func (s *Service) ReadFile(ctx context.Context, req toolscontract.ReadFileRequest) (toolscontract.ReadFileResult, error) {
	if err := ctx.Err(); err != nil {
		return toolscontract.ReadFileResult{}, err
	}
	full, relative, err := s.resolveFile(req.FilePath, req.AllowedPaths)
	if err != nil {
		return toolscontract.ReadFileResult{}, err
	}
	lines, err := s.readLines(full)
	if err != nil {
		return toolscontract.ReadFileResult{}, err
	}
	start := req.Offset
	if start <= 0 {
		start = 1
	}
	limit := req.Limit
	if limit <= 0 || limit > s.maxReadLines {
		limit = s.maxReadLines
	}
	if start > len(lines) {
		return toolscontract.ReadFileResult{FilePath: relative, StartLine: start, TotalLines: len(lines)}, nil
	}
	end := min(start+limit-1, len(lines))
	return toolscontract.ReadFileResult{
		FilePath: relative, Content: strings.Join(lines[start-1:end], "\n"),
		StartLine: start, EndLine: end, TotalLines: len(lines), Truncated: end < len(lines),
	}, nil
}

// CodeSnippet reads a source range and adds bounded surrounding context.
func (s *Service) CodeSnippet(ctx context.Context, req toolscontract.CodeSnippetRequest) (toolscontract.CodeSnippetResult, error) {
	if err := ctx.Err(); err != nil {
		return toolscontract.CodeSnippetResult{}, err
	}
	full, relative, err := s.resolveFile(req.FilePath, req.AllowedPaths)
	if err != nil {
		return toolscontract.CodeSnippetResult{}, err
	}
	lines, err := s.readLines(full)
	if err != nil {
		return toolscontract.CodeSnippetResult{}, err
	}
	start := max(req.StartLine, 1)
	end := req.EndLine
	if end < start {
		end = start
	}
	if end > len(lines) {
		end = len(lines)
	}
	contextLines := max(req.Context, 3)
	actualStart := max(start-contextLines, 1)
	actualEnd := min(end+contextLines, len(lines))
	if actualStart > len(lines) {
		return toolscontract.CodeSnippetResult{}, fmt.Errorf("file service: start line %d is out of range", start)
	}
	return toolscontract.CodeSnippetResult{
		FilePath: relative, Content: strings.Join(lines[actualStart-1:actualEnd], "\n"),
		StartLine: actualStart, EndLine: actualEnd, TotalLines: len(lines), Truncated: actualEnd < len(lines),
	}, nil
}

// ListFiles lists entries in a repository directory.
func (s *Service) ListFiles(ctx context.Context, req toolscontract.ListFilesRequest) (toolscontract.ListFilesResult, error) {
	return s.list(ctx, req.Path, req.Pattern, req.Limit, req.AllowedPaths)
}

// GlobFiles lists entries matching a repository-relative glob pattern.
func (s *Service) GlobFiles(ctx context.Context, req toolscontract.GlobFilesRequest) (toolscontract.GlobFilesResult, error) {
	result, err := s.list(ctx, req.Path, req.Pattern, req.Limit, req.AllowedPaths)
	return toolscontract.GlobFilesResult{Files: result.Files, Truncated: result.Truncated}, err
}
func (s *Service) list(ctx context.Context, pathValue, pattern string, limit int, allowed []string) (toolscontract.ListFilesResult, error) {
	base, _, err := s.resolveDirectory(pathValue, allowed)
	if err != nil {
		return toolscontract.ListFilesResult{}, err
	}
	if strings.TrimSpace(pattern) == "" {
		pattern = "*"
	}
	matches, err := filepath.Glob(filepath.Join(base, filepath.FromSlash(pattern)))
	if err != nil {
		return toolscontract.ListFilesResult{}, fmt.Errorf("file service: invalid glob: %w", err)
	}
	maxResults := limit
	if maxResults <= 0 || maxResults > s.maxListLimit {
		maxResults = s.maxListLimit
	}
	result := toolscontract.ListFilesResult{Files: make([]toolscontract.FileInfo, 0, min(len(matches), maxResults))}
	for _, match := range matches {
		if err := ctx.Err(); err != nil {
			return toolscontract.ListFilesResult{}, err
		}
		_, relative, resolveErr := s.resolveAny(match, allowed)
		if resolveErr != nil {
			continue
		}
		info, statErr := os.Stat(match)
		if statErr != nil {
			continue
		}
		result.Files = append(result.Files, toolscontract.FileInfo{
			Path: relative, IsDir: info.IsDir(), Size: info.Size(), ModifiedAt: info.ModTime().UTC().Format("2006-01-02T15:04:05Z"),
		})
		if len(result.Files) >= maxResults {
			result.Truncated = len(matches) > len(result.Files)
			break
		}
	}
	return result, nil
}
func (s *Service) resolveFile(pathValue string, allowed []string) (string, string, error) {
	full, relative, err := s.resolveAny(filepath.Join(s.root, filepath.FromSlash(pathValue)), allowed)
	if err != nil {
		return "", "", err
	}
	if !s.allowed(relative, allowed, false) {
		return "", "", fmt.Errorf("%w: %s", ErrNotAllowed, relative)
	}
	info, err := os.Stat(full)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return "", "", fmt.Errorf("file service: path is a directory: %s", pathValue)
	}
	return full, relative, nil
}
func (s *Service) resolveDirectory(pathValue string, allowed []string) (string, string, error) {
	full := s.root
	if strings.TrimSpace(pathValue) != "" {
		full = filepath.Join(s.root, filepath.FromSlash(pathValue))
	}
	resolved, relative, err := s.resolveAny(full, allowed)
	if err != nil {
		return "", "", err
	}
	if !s.allowed(relative, allowed, true) {
		return "", "", fmt.Errorf("%w: %s", ErrNotAllowed, relative)
	}
	return resolved, relative, nil
}
func (s *Service) resolveAny(pathValue string, allowed []string) (string, string, error) {
	root, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		if !os.IsPermission(err) || !pathHasNoSymlink(s.root, s.root) {
			return "", "", err
		}
		root = s.root
	}
	clean := filepath.Clean(pathValue)
	if !filepath.IsAbs(clean) {
		clean = filepath.Join(s.root, clean)
	}
	lexical, relErr := filepath.Rel(s.root, clean)
	if relErr != nil || lexical == ".." || strings.HasPrefix(lexical, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%w: %s", ErrPathDenied, pathValue)
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		if !os.IsPermission(err) || !pathHasNoSymlink(s.root, clean) {
			return "", "", err
		}
		resolved = clean
	}
	relative, err := filepath.Rel(root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%w: %s", ErrPathDenied, pathValue)
	}
	return resolved, filepath.ToSlash(relative), nil
}

// pathHasNoSymlink verifies every existing component without following links.
// It is used only when Windows denies EvalSymlinks for an otherwise readable
// path; lexical containment remains enforced by resolveAny before this check.
func pathHasNoSymlink(root, candidate string) bool {
	root = filepath.Clean(root)
	candidate = filepath.Clean(candidate)
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return false
	}
	current := root
	parts := strings.Split(relative, string(filepath.Separator))
	if relative == "." {
		parts = nil
	}
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return false
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}
func (s *Service) allowed(relative string, allowed []string, ancestors bool) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		candidate = normalize(candidate)
		if candidate == relative || (ancestors && strings.HasPrefix(candidate, relative+"/")) {
			return true
		}
	}
	return false
}
func (s *Service) readLines(pathValue string) ([]string, error) {
	info, err := os.Stat(pathValue)
	if err != nil {
		return nil, err
	}
	if info.Size() > s.maxFileBytes {
		return nil, fmt.Errorf("file service: file exceeds maximum size: %s", pathValue)
	}
	data, err := os.ReadFile(pathValue)
	if err != nil {
		return nil, err
	}
	return strings.Split(string(data), "\n"), nil
}
func normalize(value string) string {
	clean := filepath.Clean(strings.TrimSpace(strings.ReplaceAll(value, "\\", "/")))
	if clean == "." {
		return ""
	}
	return filepath.ToSlash(clean)
}
func positiveOr(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}
func positiveInt64Or(value, fallback int64) int64 {
	if value > 0 {
		return value
	}
	return fallback
}
func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}
func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}
