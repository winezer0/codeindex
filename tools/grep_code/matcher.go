package grepcode

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var skippedDirectories = map[string]bool{
	".git": true, "node_modules": true, "vendor": true, ".codegraph": true,
}

var errSearchLimit = errors.New("grep code: search limit reached")

func (s *Searcher) Search(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Pattern) == "" {
		return Result{}, ErrEmptyPattern
	}
	pattern := req.Pattern
	if req.CaseInsensitive {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return Result{}, err
	}
	root, err := s.resolve(req.Path)
	if err != nil {
		return Result{}, err
	}
	maxResults := req.MaxResults
	if maxResults <= 0 || maxResults > s.maxResults {
		maxResults = s.maxResults
	}
	result := Result{Matches: make([]Match, 0, minInt(maxResults, 32))}
	files := 0
	err = filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if filePath != root && skippedDirectories[entry.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		files++
		if files > s.maxFiles {
			result.Truncated = true
			return errSearchLimit
		}
		if !matchesGlob(req.Glob, root, filePath) {
			return nil
		}
		relPath, _ := filepath.Rel(root, filePath)
		if !allowedPath(filepath.ToSlash(relPath), req.AllowedPaths) {
			return nil
		}
		matches, ok, err := s.searchFile(ctx, re, root, filePath)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		remaining := maxResults - len(result.Matches)
		if len(matches) > remaining {
			matches = matches[:remaining]
			result.Truncated = true
		}
		result.Matches = append(result.Matches, matches...)
		if len(result.Matches) >= maxResults {
			result.Truncated = true
			return errSearchLimit
		}
		return nil
	})
	if errors.Is(err, errSearchLimit) {
		return result, nil
	}
	if err != nil {
		return Result{}, err
	}
	return result, nil
}

func (s *Searcher) searchFile(ctx context.Context, re *regexp.Regexp, root, filePath string) ([]Match, bool, error) {
	info, err := os.Stat(filePath)
	if err != nil || info.Size() > s.maxFileBytes {
		return nil, false, nil
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, false, nil
	}
	if bytes.IndexByte(data[:minInt(len(data), 4096)], 0) >= 0 {
		return nil, false, nil
	}
	lines := strings.Split(string(data), "\n")
	rel, err := filepath.Rel(root, filePath)
	if err != nil {
		return nil, false, err
	}
	rel = filepath.ToSlash(rel)
	result := make([]Match, 0)
	for lineNumber, line := range lines {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if re.MatchString(line) {
			result = append(result, Match{FilePath: rel, Line: lineNumber + 1, Content: line})
		}
	}
	return result, len(result) > 0, nil
}

func (s *Searcher) resolve(requestPath string) (string, error) {
	root, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		if !os.IsPermission(err) || !pathHasNoSymlink(s.root, s.root) {
			return "", err
		}
		root = s.root
	}
	full := s.root
	if strings.TrimSpace(requestPath) != "" {
		if filepath.IsAbs(requestPath) {
			full = filepath.Clean(requestPath)
		} else {
			full = filepath.Join(s.root, requestPath)
		}
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(full))
	if err != nil {
		if !os.IsPermission(err) || !pathHasNoSymlink(s.root, full) {
			return "", err
		}
		resolved = filepath.Clean(full)
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errorsPathTraversal(requestPath)
	}
	return resolved, nil
}

// pathHasNoSymlink verifies every existing component without following links.
// It is used only for the permission-denied fallback around EvalSymlinks.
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

func matchesGlob(pattern, root, filePath string) bool {
	if strings.TrimSpace(pattern) == "" {
		return true
	}
	rel, _ := filepath.Rel(root, filePath)
	rel = filepath.ToSlash(rel)
	pattern = filepath.ToSlash(pattern)
	if strings.Contains(pattern, "/") {
		matched, _ := path.Match(pattern, rel)
		return matched
	}
	matched, _ := path.Match(pattern, path.Base(rel))
	return matched
}

func allowedPath(filePath string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, value := range allowed {
		value = strings.Trim(strings.ReplaceAll(value, "\\", "/"), "/")
		if value == filePath {
			return true
		}
	}
	return false
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
