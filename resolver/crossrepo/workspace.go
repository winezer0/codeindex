package crossrepo

import (
	"context"
	"slices"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

type workspaceIndex struct {
	members map[string]map[string]struct{}
}

func buildWorkspaceIndex(ctx context.Context, g graph_store.ContextReader, wsFn func(repoPrefix string) string) (*workspaceIndex, error) {
	idx := &workspaceIndex{members: make(map[string]map[string]struct{})}
	if wsFn == nil {
		return idx, nil
	}
	seen := make(map[string]bool)
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	fileNodes := slices.Collect(nodes)
	for _, n := range fileNodes {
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

func buildReachabilityIndex(ctx context.Context, g graph_store.ContextReader) (*reachabilityChecker, error) {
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
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
	fileNodes := slices.Collect(nodes)
	for _, n := range fileNodes {
		if n.FilePath != "" {
			add(n.FilePath, canonicalGraphDir(n.FilePath))
		}
	}
	reader, ok := g.(importbinding.SnapshotReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	bindings, err := importbinding.ListAllInObservedScopes(ctx, reader)
	if err != nil {
		return nil, err
	}
	for _, relation := range importbinding.ResolveFileImports(fileNodes, bindings) {
		add(relation.SourceFile, canonicalGraphDir(relation.TargetFile))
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
