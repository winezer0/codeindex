package crossrepo

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type workspaceIndex struct {
	members map[string]map[string]struct{}
}

func buildWorkspaceIndex(g graph_store.Store, wsFn func(repoPrefix string) string) (*workspaceIndex, error) {
	idx := &workspaceIndex{members: make(map[string]map[string]struct{})}
	if wsFn == nil {
		return idx, nil
	}
	seen := make(map[string]bool)
	nodes, err := graph_store.ReadNodesByKindStrict(context.Background(), g, basetypes.KindFile)
	if err != nil { return nil, err }
	for n := range nodes {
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
	return idx, nil
}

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

type reachabilityChecker struct {
	reachable map[string]map[string]struct{}
}

func buildReachabilityIndex(g graph_store.Store) (*reachabilityChecker, error) {
	rc := &reachabilityChecker{reachable: make(map[string]map[string]struct{})}
	add := func(callerFile, dir string) {
		if callerFile == "" || dir == "" {
			return
		}
		callerFile = canonicalGraphPath(callerFile)
		dir = canonicalGraphPath(dir)
		set := rc.reachable[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			rc.reachable[callerFile] = set
		}
		set[dir] = struct{}{}
	}

	nodes, err := graph_store.ReadNodesByKindStrict(context.Background(), g, basetypes.KindFile)
	if err != nil { return nil, err }
	for n := range nodes {
		if n.FilePath != "" {
			add(n.FilePath, canonicalGraphDir(n.FilePath))
		}
	}

	edges, err := graph_store.ReadEdgesByKindStrict(context.Background(), g, basetypes.EdgeImports)
	if err != nil { return nil, err }
	for e := range edges {
		if e.To == "" || isUnresolvedImport(e.To) {
			continue
		}
		callerFile := e.SourceFile
		n, err := graph_store.ReadNodeStrict(context.Background(), g, e.From)
		if err != nil { return nil, err }
		if n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		target, err := graph_store.ReadNodeStrict(context.Background(), g, e.To)
		if err != nil { return nil, err }
		if target != nil && target.FilePath != "" {
			add(callerFile, canonicalGraphDir(target.FilePath))
		}
	}
	return rc, nil
}

func (rc *reachabilityChecker) CanReach(callerFile, targetDir string) bool {
	dirs, ok := rc.reachable[canonicalGraphPath(callerFile)]
	if !ok {
		return true
	}
	_, reachable := dirs[canonicalGraphPath(targetDir)]
	return reachable
}

func isUnresolvedImport(to string) bool {
	if isCanonicalExternalTarget(to) {
		return true
	}
	if _, ok := parseImportTarget(to); ok {
		return true
	}
	return isCanonicalUnresolvedTarget(to)
}
