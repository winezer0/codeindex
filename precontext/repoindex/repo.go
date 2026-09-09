// Package repo auto-derives the logical repository name from the repository root.
//
// Detection priority (high → low):
//  1. go.mod module path (standard identifier for Go projects)
//  2. package.json name field (npm project package name)
//  3. Cargo.toml package.name field (Rust project package name)
//  4. Git remote origin URL
//  5. Directory name (fallback, uses the last segment of the absolute path)
//
// Multi-repo mode: when the root is a package manager workspace,
// DetectMultiRepos expands it into multiple RepoConfig entries,
// each with an independently derived prefix.
package repoindex

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/precontext/workspace"
)

// RepoInfo holds the discovery info for a single repository.
type RepoInfo struct {
	// RootPath is the absolute path of the repository root.
	RootPath string `json:"root_path"`
	// RepoPrefix is the logical repository name, or its finalized name-and-path
	// identity when returned by repository layout discovery.
	RepoPrefix string `json:"repo_prefix"`
	// WorkspaceID identifies the workspace this repo belongs to (filled during monorepo expansion).
	WorkspaceID string `json:"workspace_id,omitempty"`
}

// DetectResult is the auto-discovery result.
type DetectResult struct {
	// Repos is the list of repositories. len=1 means single-repo, len>1 means multi-repo.
	Repos []RepoInfo `json:"repos"`
	// IsWorkspace indicates whether this was expanded as a workspace multi-repo.
	IsWorkspace bool `json:"is_workspace"`
}

// DetectRepo detects the raw logical repository name for a single repository.
// Detection order: go.mod → package.json → Cargo.toml → git remote → dirname.
func DetectRepo(ctx context.Context, absRoot string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if absRoot == "" {
		return "", nil
	}
	// 1. go.mod module path
	if prefix := detectGoModule(absRoot); prefix != "" {
		return prefix, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 2. package.json name
	if prefix := detectPackageJSONName(absRoot); prefix != "" {
		return prefix, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 3. Cargo.toml package.name
	if prefix := detectCargoName(absRoot); prefix != "" {
		return prefix, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 4. Git remote origin URL
	prefix, err := detectGitRemote(ctx, absRoot)
	if err != nil {
		return "", err
	}
	if cancelErr := ctx.Err(); cancelErr != nil {
		return "", cancelErr
	}
	if prefix != "" {
		return prefix, nil
	}
	// 5. Fallback: directory name
	return filepath.Base(absRoot), nil
}

// DetectMultiRepos detects the repo layout and automatically expands workspace monorepos into a multi-repo list.
// Non-workspace repositories return a single-element list.
func DetectMultiRepos(ctx context.Context, absRoot string) (*DetectResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if absRoot == "" {
		return &DetectResult{}, nil
	}
	// Check if this is a workspace root
	ws, err := workspace.Detect(ctx, absRoot)
	if err != nil {
		return nil, err
	}
	if ws == nil {
		// Not a workspace → single repo
		prefix, err := DetectRepo(ctx, absRoot)
		if err != nil {
			return nil, err
		}
		result := &DetectResult{
			Repos: []RepoInfo{{
				RootPath:   absRoot,
				RepoPrefix: prefix,
			}},
			IsWorkspace: false,
		}
		if err := qualifyRepoInfos(ctx, absRoot, result.Repos); err != nil {
			return nil, err
		}
		return result, nil
	}
	// Is a workspace → expand members
	members, err := workspace.ResolveMembers(ctx, absRoot, ws)
	if err != nil {
		return nil, err
	}
	if len(members) <= 1 {
		// ≤1 valid members, treat as single repo
		prefix, err := DetectRepo(ctx, absRoot)
		if err != nil {
			return nil, err
		}
		result := &DetectResult{
			Repos: []RepoInfo{{
				RootPath:    absRoot,
				RepoPrefix:  prefix,
				WorkspaceID: filepath.Base(absRoot),
			}},
			IsWorkspace: false,
		}
		if err := qualifyRepoInfos(ctx, absRoot, result.Repos); err != nil {
			return nil, err
		}
		return result, nil
	}
	// Expand into multiple repos
	workspaceName := filepath.Base(absRoot)
	repos := make([]RepoInfo, 0, len(members))
	for _, m := range members {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		absPath := filepath.Join(absRoot, filepath.FromSlash(m.Dir))
		prefix, err := deriveMemberPrefix(ctx, m, absPath)
		if err != nil {
			return nil, err
		}
		repos = append(repos, RepoInfo{
			RootPath:    absPath,
			RepoPrefix:  prefix,
			WorkspaceID: workspaceName,
		})
	}
	result := &DetectResult{
		Repos:       repos,
		IsWorkspace: true,
	}
	if err := qualifyRepoInfos(ctx, absRoot, result.Repos); err != nil {
		return nil, err
	}
	return result, nil
}

// deriveMemberPrefix derives an independent repoPrefix for a workspace member.
// Priority: read name from the member's manifest file, fallback to directory name.
func deriveMemberPrefix(ctx context.Context, m workspace.WorkspaceMember, absPath string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Try to get the name from the member's package.json name field
	if pkgJSONPath := filepath.Join(absPath, "package.json"); fileExists(pkgJSONPath) {
		if name := readPackageJSONName(pkgJSONPath); name != "" {
			return name, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Try to get the name from the member's Cargo.toml package.name field
	if cargoPath := filepath.Join(absPath, "Cargo.toml"); fileExists(cargoPath) {
		if name := readCargoName(cargoPath); name != "" {
			return name, nil
		}
	}
	// Fallback to directory name
	return filepath.Base(m.Dir), nil
}

// --- Detection source implementations ----------------------------------------
// detectGitRemote runs "git remote get-url origin" and parses the result into a repoPrefix.
// Returns empty string silently if git is unavailable or the directory is not a git repository.
func detectGitRemote(ctx context.Context, absRoot string) (string, error) {
	rootCmd := exec.CommandContext(ctx, "git", "-C", absRoot, "rev-parse", "--show-toplevel")
	rootOut, err := rootCmd.Output()
	if err != nil {
		return "", nil
	}
	gitRoot, err := filepath.Abs(strings.TrimSpace(string(rootOut)))
	if err != nil {
		return "", nil
	}
	resolvedRoot, err := filepath.Abs(absRoot)
	if err != nil {
		return "", nil
	}
	relative, err := filepath.Rel(gitRoot, resolvedRoot)
	if err != nil {
		return "", nil
	}
	if relative != "." && relative != "" {
		// A package subdirectory inside a repository may still use its tracked
		// repository remote, but arbitrary temp/untracked directories must fall
		// back to their own basename.
		trackedCmd := exec.CommandContext(ctx, "git", "-C", absRoot, "ls-files", "--", ".")
		trackedOut, trackedErr := trackedCmd.Output()
		if trackedErr != nil || strings.TrimSpace(string(trackedOut)) == "" {
			return "", nil
		}
	}
	cmd := exec.CommandContext(ctx, "git", "-C", absRoot, "remote", "get-url", "origin")
	out, err := cmd.Output()
	if err != nil {
		return "", nil // silent fallback
	}
	raw := strings.TrimSpace(string(out))
	if raw == "" {
		return "", nil
	}
	return parseGitRemote(raw), nil
}

// parseGitRemote parses a git remote URL into the org/repo form.
// Supported URL formats:
//
//	https://github.com/org/repo.git        → org/repo
//	git@github.com:org/repo.git             → org/repo
//	ssh://git@github.com/org/repo.git       → org/repo
//	ssh://git@github.com:22/org/repo.git    → org/repo
func parseGitRemote(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Remove trailing .git
	raw = strings.TrimSuffix(raw, ".git")
	// 1. Standard URL protocol formats: ssh:// http:// https:// git:// git+ssh://
	for _, prefix := range []string{"git+ssh://", "git+https://", "ssh://", "https://", "http://", "git://"} {
		if strings.HasPrefix(raw, prefix) {
			rest := raw[len(prefix):]
			// Remove user@ part
			if atIdx := strings.Index(rest, "@"); atIdx >= 0 {
				rest = rest[atIdx+1:]
			}
			// Remove host:port part (up to the first /)
			if slashIdx := strings.Index(rest, "/"); slashIdx >= 0 {
				rest = rest[slashIdx+1:]
				// Take the last two path segments
				parts := strings.Split(rest, "/")
				if len(parts) >= 2 {
					return strings.Join(parts[len(parts)-2:], "/")
				}
				return rest
			}
			return rest
		}
	}
	// 2. SCP-style git@github.com:org/repo
	if colonIdx := strings.Index(raw, ":"); colonIdx >= 0 {
		// Replace : with / and remove user@ part
		scp := raw[:colonIdx] + "/" + raw[colonIdx+1:]
		if atIdx := strings.Index(scp, "@"); atIdx >= 0 {
			scp = scp[atIdx+1:]
		}
		parts := strings.Split(scp, "/")
		if len(parts) >= 2 {
			return strings.Join(parts[len(parts)-2:], "/")
		}
		return scp
	}
	// 3. Bare path (rare)
	parts := strings.Split(raw, "/")
	if len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], "/")
	}
	return raw
}

// detectGoModule extracts the module path from go.mod.
func detectGoModule(absRoot string) string {
	data, err := os.ReadFile(filepath.Join(absRoot, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("module ")) {
			return string(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("module "))))
		}
	}
	return ""
}

// detectPackageJSONName reads the name field from package.json.
func detectPackageJSONName(absRoot string) string {
	return readPackageJSONName(filepath.Join(absRoot, "package.json"))
}

// readPackageJSONName reads the name field from package.json.
func readPackageJSONName(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return ""
	}
	return manifest.Name
}

// detectCargoName reads the package.name field from Cargo.toml.
func detectCargoName(absRoot string) string {
	return readCargoName(filepath.Join(absRoot, "Cargo.toml"))
}

// readCargoName reads the package.name field from Cargo.toml.
func readCargoName(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	// Scan line by line for name = "xxx" under [package]
	lines := bytes.Split(data, []byte("\n"))
	inPackage := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(string(line))
		if trimmed == "[package]" {
			inPackage = true
			continue
		}
		if inPackage && strings.HasPrefix(trimmed, "[") {
			inPackage = false
			continue
		}
		if inPackage && strings.HasPrefix(trimmed, "name") {
			// name = "xxx" or name = 'xxx'
			if eqIdx := strings.Index(trimmed, "="); eqIdx >= 0 {
				val := strings.TrimSpace(trimmed[eqIdx+1:])
				val = strings.Trim(val, "\"'")
				if val != "" {
					return val
				}
			}
		}
	}
	return ""
}

// fileExists checks whether a file exists.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
