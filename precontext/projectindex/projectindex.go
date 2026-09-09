// Package projectindex builds project boundary indices during Phase0.
package projectindex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/scope"
)

// Project represents a discovered project boundary within a repository.
type Project struct {
	ID      string
	Root    string
	RelRoot string
}

// Index stores project boundaries within a repository, queried by file path in later phases.
type Index struct {
	root     string
	projects map[string]Project
	ordered  []string
	mu       sync.RWMutex
}

// New creates an empty project boundary index.
func New() *Index {
	return &Index{
		projects: map[string]Project{},
	}
}

// ScanRepo scans the repository directory, collecting directories containing project markers.
func (idx *Index) ScanRepo(root string) error {
	policy, err := excludes.DefaultPolicySpec().Build(root, nil)
	if err != nil {
		return err
	}
	return idx.ScanRepoWithPolicy(root, policy)
}

// ScanRepoWithPolicy scans the repository using the supplied exclusion policy.
func (idx *Index) ScanRepoWithPolicy(root string, policy *excludes.Policy) error {
	return idx.ScanRepoWithPolicyContext(context.Background(), root, policy)
}

// ScanRepoWithPolicyContext scans project boundaries while honoring cancellation during traversal.
func (idx *Index) ScanRepoWithPolicyContext(scanCtx context.Context, root string, policy *excludes.Policy) error {
	if scanCtx == nil {
		scanCtx = context.Background()
	}
	if policy == nil {
		return fmt.Errorf("exclusion policy is nil")
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	idx.root = root
	idx.projects = map[string]Project{".": {ID: ".", Root: root, RelRoot: "."}}
	idx.ordered = []string{"."}
	if root == "" {
		return nil
	}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if cancelErr := scanCtx.Err(); cancelErr != nil {
			return cancelErr
		}
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if policy != nil {
			excluded, matchErr := policy.Match(path, true)
			if matchErr != nil {
				return matchErr
			}
			if excluded {
				return filepath.SkipDir
			}
		}
		if policy == nil && shouldSkipDir(root, path) {
			return filepath.SkipDir
		}
		if hasProjectMarker(path) {
			idx.addProjectLocked(root, path)
		}
		return nil
	})
	idx.ordered = idx.ordered[:0]
	for rel := range idx.projects {
		idx.ordered = append(idx.ordered, rel)
	}
	sort.Slice(idx.ordered, func(i, j int) bool {
		if len(idx.ordered[i]) == len(idx.ordered[j]) {
			return idx.ordered[i] < idx.ordered[j]
		}
		return len(idx.ordered[i]) > len(idx.ordered[j])
	})
	return err
}

// LookupRelPath returns the project a file belongs to, matching the longest project root prefix.
func (idx *Index) LookupRelPath(relPath string) (Project, bool) {
	if idx == nil {
		return Project{}, false
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	relPath = normalizeRel(relPath)
	for _, relRoot := range idx.ordered {
		if pathInProject(relPath, relRoot) {
			project, ok := idx.projects[relRoot]
			return project, ok
		}
	}
	return idx.projects["."], true
}

// LookupID returns the project with the exact repository-relative identity.
func (idx *Index) LookupID(projectID string) (Project, bool) {
	if idx == nil {
		return Project{}, false
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	project, ok := idx.projects[normalizeRel(projectID)]
	return project, ok
}

func (idx *Index) addProjectLocked(root, path string) {
	rel, err := scope.ProjectID(root, path)
	if err != nil {
		return
	}
	idx.projects[rel] = Project{
		ID:      rel,
		Root:    path,
		RelRoot: rel,
	}
}

// Projects returns all discovered projects in deterministic root-depth order.
func (idx *Index) Projects() []Project {
	if idx == nil {
		return nil
	}
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	projects := make([]Project, 0, len(idx.projects))
	for _, relRoot := range idx.ordered {
		projects = append(projects, idx.projects[relRoot])
	}
	return projects
}
func shouldSkipDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	rel = normalizeRel(rel)
	if rel == "." {
		return false
	}
	base := filepath.Base(rel)
	if strings.HasPrefix(base, ".") {
		return true
	}
	switch base {
	case "vendor", "node_modules", "dist", "build", ".git", ".idea":
		return true
	default:
		return false
	}
}
func hasProjectMarker(dir string) bool {
	for _, marker := range ProjectMarkers {
		info, err := os.Stat(filepath.Join(dir, marker))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	projects, err := filepath.Glob(filepath.Join(dir, "*.csproj"))
	if err == nil && len(projects) > 0 {
		return true
	}
	return false
}
func normalizeRel(path string) string {
	path = filepath.ToSlash(path)
	path = strings.TrimPrefix(path, "./")
	if path == "" {
		return "."
	}
	return path
}
func pathInProject(relPath, relRoot string) bool {
	if relRoot == "." {
		return true
	}
	return relPath == relRoot || strings.HasPrefix(relPath, relRoot+"/")
}
