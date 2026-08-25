package repoindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const repoPrefixSeparator = "|"

// BuildRepoPrefix builds the externally visible repository identity from a logical name and path.
func BuildRepoPrefix(repoName, workspaceRoot, repoRoot string) (string, error) {
	name := strings.TrimSpace(repoName)
	if name == "" {
		return "", fmt.Errorf("repository name is empty")
	}
	if strings.TrimSpace(workspaceRoot) == "" {
		return "", fmt.Errorf("workspace root is empty")
	}
	if strings.TrimSpace(repoRoot) == "" {
		return "", fmt.Errorf("repository root is empty")
	}

	workspacePath, err := canonicalRepoPath(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("canonicalize workspace root: %w", err)
	}
	repoPath, err := canonicalRepoPath(repoRoot)
	if err != nil {
		return "", fmt.Errorf("canonicalize repository root: %w", err)
	}
	relative, err := filepath.Rel(workspacePath, repoPath)
	if err != nil {
		return "", fmt.Errorf("compute repository path relative to workspace: %w", err)
	}
	if relative == "" {
		relative = "."
	}
	relative = filepath.ToSlash(filepath.Clean(relative))
	if runtime.GOOS == "windows" {
		relative = strings.ToLower(relative)
	}

	escapedRelative := escapeRepoPrefixPart(relative)
	if strings.HasSuffix(name, repoPrefixSeparator+escapedRelative) {
		return name, nil
	}
	return escapeRepoPrefixPart(name) + repoPrefixSeparator + escapedRelative, nil
}

func qualifyRepoInfos(ctx context.Context, workspaceRoot string, repos []RepoInfo) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for i := range repos {
		if err := ctx.Err(); err != nil {
			return err
		}
		prefix, err := BuildRepoPrefix(repos[i].RepoPrefix, workspaceRoot, repos[i].RootPath)
		if err != nil {
			return err
		}
		repos[i].RepoPrefix = prefix
	}
	return nil
}

func canonicalRepoPath(path string) (string, error) {
	return canonicalRepoPathWith(path, filepath.EvalSymlinks)
}

func canonicalRepoPathWith(path string, resolveSymlinks func(string) (string, error)) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absPath = filepath.Clean(absPath)
	resolved, err := resolveSymlinks(absPath)
	if err != nil {
		if !os.IsPermission(err) {
			return "", err
		}
		// Some Windows sandboxes deny final-path lookup for otherwise readable
		// temporary directories. The absolute path remains a stable identity
		// fallback when symlink resolution is unavailable for that reason.
		resolved = absPath
	}
	resolved = filepath.Clean(resolved)
	if runtime.GOOS == "windows" {
		resolved = strings.ToLower(resolved)
	}
	return resolved, nil
}

func escapeRepoPrefixPart(value string) string {
	value = strings.ReplaceAll(value, "%", "%25")
	return strings.ReplaceAll(value, repoPrefixSeparator, "%7C")
}
