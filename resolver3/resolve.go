// Package resolver3 resolves UNRS graph edges to concrete nodes.
//
// The resolve pipeline uses a ResolverContext — a set of in-memory indexes
// built once at the start of ResolveAll — so that each edge's target lookup
// is O(matched candidates) instead of O(total graph nodes).
package resolver3

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// const unresolvedPrefix = "UNRS::" — already defined below for clarity.
const unresolvedPrefix = "UNRS::"

// ResolverContext holds pre-built indexes for the resolve pipeline.
// Built once by buildResolverContext, then read-only during edge resolution.
type ResolverContext struct {
	// nodeByID caches nodes for O(1) ID lookup.
	nodeByID map[string]*basetypes.Node
	// nodesByName caches name → nodes for O(1) name lookup.
	nodesByName map[string][]*basetypes.Node
	// dirIndex maps directory path → file nodes in that directory.
	dirIndex map[string][]*basetypes.Node
	// depModuleIndex maps repo → module entries (from dep:: contract nodes).
	depModuleIndex map[string][]depModuleEntry
	// reachableDirsByFile maps caller file → set of directories reachable via imports.
	reachableDirsByFile map[string]map[string]struct{}
	// workspaceRepos maps workspaceID → set of repo prefixes.
	workspaceRepos map[string]map[string]struct{}
	// repoWorkspaces maps repo prefix → workspaceID.
	repoWorkspaces map[string]string
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

// buildResolverContext pre-loads all indexes needed by the resolve pipeline.
func buildResolverContext(g graph_store.Store) *ResolverContext {
	ctx := &ResolverContext{
		nodeByID:            make(map[string]*basetypes.Node),
		nodesByName:         make(map[string][]*basetypes.Node),
		dirIndex:            make(map[string][]*basetypes.Node),
		depModuleIndex:      make(map[string][]depModuleEntry),
		reachableDirsByFile: make(map[string]map[string]struct{}),
		workspaceRepos:      make(map[string]map[string]struct{}),
		repoWorkspaces:      make(map[string]string),
	}

	// Index all nodes by ID and name.
	nodes := g.AllNodes()
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ctx.nodeByID[n.ID] = n
		if n.Name != "" {
			ctx.nodesByName[n.Name] = append(ctx.nodesByName[n.Name], n)
		}
	}

	// Build directory index from file nodes.
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.FilePath == "" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		ctx.dirIndex[dir] = append(ctx.dirIndex[dir], n)
	}

	// Build dependency module index from dep:: contract nodes.
	for n := range g.NodesByKind(basetypes.KindContract) {
		if n == nil {
			continue
		}
		mp := extractModulePath(n.ID)
		if mp == "" || strings.Contains(mp, "::") {
			continue
		}
		repo := n.PkgName
		if repo == "" {
			repo = n.RepoPrefix
		}
		ctx.depModuleIndex[repo] = append(ctx.depModuleIndex[repo], depModuleEntry{
			modulePath: mp,
			node:       n,
		})
	}

	// Build import-reachability index.
	ctx.buildReachabilityIndex(g)

	return ctx
}

// resolveEdge resolves a single UNRS edge using layered resolution:
// 1. For import targets: match via dep module index + directory index.
// 2. For name targets: same-package first, then import-reachable, then workspace-wide.
// Returns true if resolved.
func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	target := strings.TrimPrefix(e.To, unresolvedPrefix)
	if target == "" {
		return false
	}

	if strings.HasPrefix(target, "import::") {
		return r.resolveImport(ctx, e, strings.TrimPrefix(target, "import::"))
	}

	// Try package-aware resolution for UNRS edges with PkgName (imported package calls).
	if tn := basetypes.ParseUnifiedNodeID(e.To); tn.PkgName != "" && (tn.Method != "" || tn.Name != "") {
		if r.resolveImportedCall(ctx, e, tn) {
			return true
		}
	}

	return r.resolveByName(ctx, e, target)
}

// resolveImportedCall attempts to resolve a call to an imported package symbol
// by matching PkgName + Method/Name against indexed definition nodes.
func (r *Resolver) resolveImportedCall(ctx *ResolverContext, e *basetypes.Edge, tn basetypes.ToNode) bool {
	methodName := tn.Method
	if methodName == "" {
		methodName = tn.Name
	}
	if methodName == "" {
		return false
	}

	candidates := ctx.nodesByName[methodName]
	if len(candidates) == 0 {
		return false
	}

	callerNode := r.callerNode(ctx, e)
	callerRepo := callerPkgName(callerNode)
	importPath := tn.PkgName

	// Layer 1: same-repo candidate whose file directory matches the import path.
	if callerRepo != "" {
		for _, c := range candidates {
			if pkgName(c) != callerRepo && c.RepoPrefix != callerRepo {
				continue
			}
			if c.FilePath == "" {
				continue
			}
			dir := filepath.ToSlash(filepath.Dir(c.FilePath))
			if dirMatchesImport(dir, importPath) {
				e.To = c.ID
				e.Confidence = 0.92
				e.Origin = basetypes.OriginASTResolved
				return true
			}
		}
	}

	// Layer 2: cross-repo candidate whose file directory matches the import path.
	for _, c := range candidates {
		if c.FilePath == "" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(c.FilePath))
		if dirMatchesImport(dir, importPath) {
			e.To = c.ID
			e.Confidence = 0.75
			e.Origin = basetypes.OriginTextMatched
			e.CrossRepo = true
			return true
		}
	}

	// Layer 3: unique same-repo candidate by name alone.
	if callerRepo != "" {
		var sameRepoMatch *basetypes.Node
		matchCount := 0
		for _, c := range candidates {
			if pkgName(c) == callerRepo || c.RepoPrefix == callerRepo {
				matchCount++
				sameRepoMatch = c
			}
		}
		if matchCount == 1 && sameRepoMatch != nil {
			e.To = sameRepoMatch.ID
			e.Confidence = 0.65
			e.Origin = basetypes.OriginTextMatched
			return true
		}
	}

	return false
}

// dirMatchesImport checks if a file directory matches an import path.
func dirMatchesImport(dir, importPath string) bool {
	if dir == "" || importPath == "" {
		return false
	}
	if dir == importPath {
		return true
	}
	if strings.HasSuffix(dir, "/"+importPath) {
		return true
	}
	// Last-component match: dir="/src/pkgutils", importPath="pkgutils"
	if lastPathComp(dir) == lastPathComp(importPath) && lastPathComp(importPath) != "" {
		return true
	}
	return false
}

func (r *Resolver) resolveImport(ctx *ResolverContext, e *basetypes.Edge, path string) bool {
	callerNode := r.callerNode(ctx, e)
	callerRepo := callerPkgName(callerNode)

	// Priority 1: exact directory match.
	if files := ctx.dirIndex[path]; len(files) > 0 {
		e.To = files[0].ID
		e.Confidence = 0.95
		e.Origin = basetypes.OriginASTResolved
		return true
	}

	// Priority 2: module index (go.mod deps).
	if entries := ctx.depModuleIndex[callerRepo]; len(entries) > 0 {
		for _, entry := range entries {
			if entry.modulePath == path || strings.HasPrefix(path, entry.modulePath+"/") {
				e.To = entry.node.ID
				e.Confidence = 0.9
				e.Origin = basetypes.OriginASTResolved
				return true
			}
		}
	}

	// Priority 3: last-component directory fallback.
	// Sort directory keys for deterministic selection.
	if last := lastPathComp(path); last != "" {
		dirs := make([]string, 0, len(ctx.dirIndex))
		for dir := range ctx.dirIndex {
			if lastPathComp(dir) == last {
				dirs = append(dirs, dir)
			}
		}
		if len(dirs) > 0 {
			sort.Strings(dirs)
			e.To = ctx.dirIndex[dirs[0]][0].ID
			e.Confidence = 0.7
			e.Origin = basetypes.OriginASTResolved
			return true
		}
	}

	// Downgrade to external if no internal target found.
	e.To = basetypes.ToNode{
		NodeKind: basetypes.KindImport, Name: path, PkgName: path,
		IsResolved: true,
	}.ToNodeID()
	e.Source = basetypes.SourceImport
	e.Confidence = 0.6
	e.Origin = basetypes.OriginTextMatched
	return true
}

func (r *Resolver) resolveByName(ctx *ResolverContext, e *basetypes.Edge, name string) bool {
	candidates := ctx.nodesByName[name]
	if len(candidates) == 0 {
		return false
	}

	callerNode := r.callerNode(ctx, e)
	callerRepo := callerPkgName(callerNode)
	callerFile := callerFilePath(callerNode, e)
	callerDir := filepath.Dir(callerFile)

	// Layer 1: same package (highest confidence).
	for _, c := range candidates {
		if pkgName(c) == callerRepo && callerRepo != "" {
			e.To = c.ID
			e.Confidence = 0.95
			e.Origin = basetypes.OriginASTResolved
			return true
		}
	}

	// Layer 2: import-reachable directory.
	reachable := ctx.reachableDirsByFile[callerFile]
	if reachable == nil {
		reachable = ctx.reachableDirsByFile[callerDir]
	}
	for _, c := range candidates {
		if c.FilePath != "" {
			dir := filepath.Dir(c.FilePath)
			if dir == callerDir {
				e.To = c.ID
				e.Confidence = 0.85
				e.Origin = basetypes.OriginASTResolved
				return true
			}
			if reachable != nil {
				if _, ok := reachable[dir]; ok {
					e.To = c.ID
					e.Confidence = 0.85
					e.Origin = basetypes.OriginASTResolved
					return true
				}
			}
		}
	}

	// Layer 3: same repo fallback (lower confidence).
	if callerRepo != "" {
		for _, c := range candidates {
			if c.PkgName == callerRepo || c.RepoPrefix == callerRepo {
				e.To = c.ID
				e.Confidence = 0.7
				e.Origin = basetypes.OriginTextMatched
				return true
			}
		}
	}

	// Layer 3.5: cross-repo same-workspace resolution.
	if callerRepo != "" && r.workspaceMembership != nil {
		callerWS := r.workspaceMembership(callerRepo)
		if callerWS != "" {
			for _, c := range candidates {
				cRepo := c.RepoPrefix
				if cRepo == "" {
					cRepo = c.PkgName
				}
				if cRepo == callerRepo || cRepo == "" {
					continue
				}
				cWS := r.workspaceMembership(cRepo)
				if cWS == callerWS {
					e.To = c.ID
					e.Confidence = 0.6
					e.Origin = basetypes.OriginTextMatched
					return true
				}
			}
		}
	}

	// Layer 4: global fallback.
	// When workspace callback is set, only match candidates in the same workspace.
	if r.workspaceMembership != nil && callerRepo != "" {
		callerWS := r.workspaceMembership(callerRepo)
		if callerWS != "" {
			for _, c := range candidates {
				cRepo := c.RepoPrefix
				if cRepo == "" {
					cRepo = c.PkgName
				}
				cWS := r.workspaceMembership(cRepo)
				if cWS == callerWS {
					e.To = c.ID
					e.Confidence = 0.5
					e.Origin = basetypes.OriginTextMatched
					return true
				}
			}
		// No same-workspace candidate: leave as unresolved rather than
		// creating a fake resolved node.
		return false
		}
	}

	// No workspace callback: global first match (backward compatible).
	e.To = candidates[0].ID
	e.Confidence = 0.5
	e.Origin = basetypes.OriginTextMatched
	return true
}

// callerNode finds the function/method/struct node that originates the edge.
func (r *Resolver) callerNode(ctx *ResolverContext, e *basetypes.Edge) *basetypes.Node {
	if n := ctx.nodeByID[e.From]; n != nil {
		return n
	}
	return nil
}

func pkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	if n.PkgName != "" {
		return n.PkgName
	}
	return n.RepoPrefix
}

func callerFilePath(n *basetypes.Node, e *basetypes.Edge) string {
	if n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}

func callerPkgName(n *basetypes.Node) string {
	if n == nil {
		return ""
	}
	return pkgName(n)
}

// ResolveAllWithContext resolves all UNRS edges using a pre-built context.
// Also re-matches NODE:: edges with Source:ext (imported package calls) against
// indexed definition nodes so that internal package methods link to their source.
// Returns the number of edges resolved.
func (r *Resolver) ResolveAllWithContext() int {
	ctx := buildResolverContext(r.graph)
	count := 0
	var batch []graph_store.EdgeReindex

	// Pass 1: resolve UNRS edges (unresolved local calls).
	for _, e := range r.graph.AllEdges() {
		if !strings.HasPrefix(e.To, unresolvedPrefix) {
			continue
		}
		oldTo := e.To
		if r.resolveEdge(ctx, e) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}

	// Pass 2: re-match NODE:: + Source:ext edges (imported package calls)
	// against indexed definition nodes. The extractor marks these as resolved
	// because the import path is known, but the actual definition node may now
	// exist in the graph after indexing.
	for _, e := range r.graph.AllEdges() {
		if !basetypes.IsExternalSource(e.Source) {
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if !tn.IsResolved {
			continue
		}
		oldTo := e.To
		if r.resolveImportedCall(ctx, e, tn) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}

	if len(batch) > 0 {
		r.graph.ReindexEdges(batch)
	}

	// Resolve ext::import::* edges to module nodes.
	count += r.resolveModuleLinks(ctx)

	return count
}

// resolveModuleLinks resolves ext::import::* edges to Phase 0 module nodes.
func (r *Resolver) resolveModuleLinks(ctx *ResolverContext) int {
	count := 0
	var batch []graph_store.EdgeReindex
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		importPath := strings.TrimPrefix(e.To, "ext::import::")
		if importPath == e.To {
			continue
		}
		oldTo := e.To
		if mod := findModuleNode(ctx, importPath); mod != nil {
			e.To = mod.ID
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
	if len(batch) > 0 {
		r.graph.ReindexEdges(batch)
	}
	return count
}

func findModuleNode(ctx *ResolverContext, importPath string) *basetypes.Node {
	var best *basetypes.Node
	bestLen := 0
	for _, n := range ctx.nodeByID {
		if n == nil || n.Kind != basetypes.KindModule {
			continue
		}
		name := n.Name
		if name == "" {
			name = modulePathFromID(n.ID)
		}
		if name == "" {
			continue
		}
		if importPath == name {
			return n
		}
		if strings.HasPrefix(importPath, name+"/") && len(name) > bestLen {
			best = n
			bestLen = len(name)
		}
	}
	return best
}

func modulePathFromID(id string) string {
	if idx := strings.Index(id, "module::"); idx >= 0 {
		rest := id[idx+8:]
		if parts := strings.SplitN(rest, "::", 2); len(parts) == 2 {
			return parts[1]
		}
		return rest
	}
	return ""
}

// Ensure imports used.
var _ = sync.WaitGroup{}
