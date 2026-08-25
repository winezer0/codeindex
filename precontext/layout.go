package precontext

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/pkg/excludes"
	"github.com/winezer0/codeindex/precontext/repoindex"
)

// Layout represents the context collection after Phase0 completes repo layout discovery on the index root.
type Layout struct {
	RootPath    string
	WorkspaceID string
	IsWorkspace bool
	Repos       []*Context
	Errors      []error
}

// ScanLayout first discovers the repo layout, then builds the complete parser pre-context for each repo.
func ScanLayout(input ScanInput) *Layout {
	root := effectiveRoot(input.RootPath)
	layout := &Layout{RootPath: root}
	if root == "" {
		return layout
	}

	detected, err := repoindex.DetectLayout(root)
	if err != nil {
		layout.Errors = append(layout.Errors, err)
		return layout
	}

	layout.IsWorkspace = detected.IsWorkspace
	layout.Repos = make([]*Context, 0, len(detected.Repos))
	spec := excludes.DefaultPolicySpec()
	if input.Exclusions != nil {
		spec = *input.Exclusions
	}
	for _, repoInfo := range detected.Repos {
		if input.RepoPrefix != "" {
			repoInfo.RepoPrefix = input.RepoPrefix
		}
		if input.WorkspaceID != "" {
			repoInfo.WorkspaceID = input.WorkspaceID
		}
		if layout.WorkspaceID == "" {
			layout.WorkspaceID = repoInfo.WorkspaceID
		}

		nestedRoots := nestedRelRootsForRepo(repoInfo.RootPath, detected.Repos)
		policy, policyErr := spec.Build(repoInfo.RootPath, nestedRoots)
		scanInput := ScanInput{
			RootPath:      repoInfo.RootPath,
			WorkspaceRoot: root,
			RepoPrefix:    repoInfo.RepoPrefix,
			WorkspaceID:   repoInfo.WorkspaceID,
			Exclusions:    input.Exclusions,
			PackageIndex:  input.PackageIndex,
			ProjectIndex:  input.ProjectIndex,
			ModuleIndex:   input.ModuleIndex,
			TSAliasCache:  input.TSAliasCache,
		}
		var ctx *Context
		if policyErr != nil {
			ctx = newContext(scanInput, effectiveRoot(repoInfo.RootPath))
			ctx.Errors = append(ctx.Errors, fmt.Errorf("build exclusion policy: %w", policyErr))
		} else {
			ctx = ScanWithPolicy(scanInput, policy)
		}
		ctx.ExcludedRelRoots = nestedRoots
		layout.Errors = append(layout.Errors, ctx.Errors...)
		layout.Repos = append(layout.Repos, ctx)
	}
	assignNestedExcludes(layout.Repos)
	return layout
}

func assignNestedExcludes(repos []*Context) {
	for _, parent := range repos {
		parent.ExcludedRelRoots = nestedRelRoots(parent, repos)
	}
}

func nestedRelRoots(parent *Context, repos []*Context) []string {
	if parent == nil || parent.Repo.RootPath == "" {
		return nil
	}
	out := make([]string, 0)
	for _, child := range repos {
		rel, ok := nestedRelRoot(parent.Repo.RootPath, child)
		if ok {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

func nestedRelRootsForRepo(parentRoot string, repos []repoindex.RepoInfo) []string {
	if parentRoot == "" {
		return nil
	}
	out := make([]string, 0)
	for _, child := range repos {
		rel, ok := nestedRelRootPath(parentRoot, child.RootPath)
		if ok {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

func nestedRelRoot(parentRoot string, child *Context) (string, bool) {
	if child == nil || child.Repo.RootPath == "" {
		return "", false
	}
	return nestedRelRootPath(parentRoot, child.Repo.RootPath)
}

func nestedRelRootPath(parentRoot, childRoot string) (string, bool) {
	rel, err := filepath.Rel(parentRoot, childRoot)
	upPrefix := ".." + string(filepath.Separator)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, upPrefix) || filepath.IsAbs(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
