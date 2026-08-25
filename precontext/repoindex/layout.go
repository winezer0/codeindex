package repoindex

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DetectLayout detects the complete repo layout under the project path, including workspace members and nested git repos.
func DetectLayout(absRoot string) (*DetectResult, error) {
	return DetectLayoutContext(context.Background(), absRoot)
}

// DetectLayoutContext detects repository layout while honoring cancellation during nested-repository discovery.
func DetectLayoutContext(ctx context.Context, absRoot string) (*DetectResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	base, err := DetectMultiRepos(absRoot)
	if err != nil {
		return nil, err
	}
	repos := make(map[string]RepoInfo)
	for _, repoInfo := range base.Repos {
		addRepoInfo(repos, repoInfo)
	}
	if len(repos) == 0 && absRoot != "" {
		prefix, err := DetectRepo(absRoot)
		if err != nil {
			return nil, err
		}
		addRepoInfo(repos, RepoInfo{RootPath: absRoot, RepoPrefix: prefix})
	}

	nested, err := discoverNestedGitReposContext(ctx, absRoot)
	if err != nil {
		return nil, err
	}
	for _, root := range nested {
		prefix, err := DetectRepo(root)
		if err != nil {
			return nil, err
		}
		addRepoInfo(repos, RepoInfo{RootPath: root, RepoPrefix: prefix})
	}

	out := sortedRepos(repos)
	workspaceID := detectWorkspaceID(absRoot, out, base.IsWorkspace)
	if len(out) > 1 {
		for i := range out {
			if out[i].WorkspaceID == "" {
				out[i].WorkspaceID = workspaceID
			}
		}
	}
	for i := range out {
		prefix, err := BuildRepoPrefix(out[i].RepoPrefix, absRoot, out[i].RootPath)
		if err != nil {
			return nil, err
		}
		out[i].RepoPrefix = prefix
	}
	return &DetectResult{
		Repos:       out,
		IsWorkspace: base.IsWorkspace || len(out) > 1,
	}, nil
}

func addRepoInfo(repos map[string]RepoInfo, info RepoInfo) {
	root := cleanAbs(info.RootPath)
	if root == "" {
		return
	}
	info.RootPath = root
	repos[strings.ToLower(root)] = info
}

func sortedRepos(repos map[string]RepoInfo) []RepoInfo {
	out := make([]RepoInfo, 0, len(repos))
	for _, repoInfo := range repos {
		out = append(out, repoInfo)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RootPath < out[j].RootPath
	})
	return out
}

func detectWorkspaceID(absRoot string, repos []RepoInfo, explicit bool) string {
	if explicit && len(repos) > 0 && repos[0].WorkspaceID != "" {
		return repos[0].WorkspaceID
	}
	return filepath.Base(absRoot)
}

func discoverNestedGitRepos(absRoot string) ([]string, error) {
	return discoverNestedGitReposContext(context.Background(), absRoot)
}

func discoverNestedGitReposContext(ctx context.Context, absRoot string) ([]string, error) {
	root := cleanAbs(absRoot)
	if root == "" {
		return nil, nil
	}
	var repos []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if cancelErr := ctx.Err(); cancelErr != nil {
			return cancelErr
		}
		if err != nil || !d.IsDir() {
			return nil
		}
		if shouldSkipDiscoveryDir(root, path) {
			return filepath.SkipDir
		}
		if cleanAbs(path) != root && hasGitBoundary(path) {
			repos = append(repos, cleanAbs(path))
		}
		return nil
	})
	sort.Strings(repos)
	return repos, err
}

func shouldSkipDiscoveryDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return false
	}
	base := filepath.Base(path)
	switch base {
	case ".git", ".idea", "node_modules", "vendor", "dist", "build", "target":
		return true
	default:
		return false
	}
}

func hasGitBoundary(root string) bool {
	_, err := os.Stat(filepath.Join(root, ".git"))
	return err == nil
}

func cleanAbs(path string) string {
	if path == "" {
		return ""
	}
	if abs, err := filepath.Abs(path); err == nil {
		return filepath.Clean(abs)
	}
	return filepath.Clean(path)
}
