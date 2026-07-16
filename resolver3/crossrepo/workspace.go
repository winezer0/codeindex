package crossrepo

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// workspaceIndex maps workspaceID → set of repo prefixes in that workspace.
type workspaceIndex struct {
	members map[string]map[string]struct{}
}

// buildWorkspaceIndex constructs the workspace index from repo→workspace mapping.
func buildWorkspaceIndex(g graph_store.Store, wsFn func(repoPrefix string) string) *workspaceIndex {
	idx := &workspaceIndex{members: make(map[string]map[string]struct{})}
	if wsFn == nil {
		return idx
	}
	seen := make(map[string]bool)
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.RepoPrefix == "" || seen[n.RepoPrefix] {
			continue
		}
		seen[n.RepoPrefix] = true
		wsID := wsFn(n.RepoPrefix)
		if wsID == "" {
			continue
		}
		if idx.members[wsID] == nil {
			idx.members[wsID] = make(map[string]struct{})
		}
		idx.members[wsID][n.RepoPrefix] = struct{}{}
	}
	return idx
}

// SameWorkspace reports whether two repo prefixes are in the same workspace.
func (wi *workspaceIndex) SameWorkspace(repoA, repoB string) bool {
	if repoA == repoB {
		return true
	}
	for _, members := range wi.members {
		_, aOK := members[repoA]
		_, bOK := members[repoB]
		if aOK && bOK {
			return true
		}
	}
	return false
}

// reachabilityChecker checks whether a target directory is reachable from a caller file
// via import edges. Returns a function that checks reachability.
type reachabilityChecker struct {
	reachable map[string]map[string]struct{}
}

// buildReachabilityIndex constructs the import-reachability index.
func buildReachabilityIndex(g graph_store.Store) *reachabilityChecker {
	rc := &reachabilityChecker{reachable: make(map[string]map[string]struct{})}
	add := func(callerFile, dir string) {
		if callerFile == "" || dir == "" {
			return
		}
		set := rc.reachable[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			rc.reachable[callerFile] = set
		}
		set[dir] = struct{}{}
	}

	// Seed: every file's own directory is reachable.
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}

	// Walk import edges.
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e.To == "" || isUnresolvedImport(e.To) {
			continue
		}
		callerFile := e.SourceFile
		if n := g.GetNode(e.From); n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		if target := g.GetNode(e.To); target != nil && target.FilePath != "" {
			add(callerFile, filepath.Dir(target.FilePath))
		}
	}
	return rc
}

// CanReach reports whether the caller file can reach the target directory.
func (rc *reachabilityChecker) CanReach(callerFile, targetDir string) bool {
	dirs, ok := rc.reachable[callerFile]
	if !ok {
		return true // No restriction if caller has no imports
	}
	_, reachable := dirs[targetDir]
	return reachable
}

func isUnresolvedImport(to string) bool {
	return strings.HasPrefix(to, "UNRS::") ||
		strings.HasPrefix(to, "import::") ||
		strings.HasPrefix(to, basetypes.ExternalNodePrefix)
}
