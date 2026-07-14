// Package resolver3 resolves UNRS graph edges to concrete nodes.
//
// The resolve pipeline uses a ResolverContext — a set of in-memory indexes
// built once at the start of ResolveAll — so that each edge's target lookup
// is O(matched candidates) instead of O(total graph nodes).
package resolver3

import (
	"path/filepath"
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

func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.Store) {
	add := func(callerFile, dir string) {
		if callerFile == "" || dir == "" {
			return
		}
		set := ctx.reachableDirsByFile[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			ctx.reachableDirsByFile[callerFile] = set
		}
		set[dir] = struct{}{}
	}

	// Seed: every file's own directory is reachable.
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}

	// Walk import edges to build transitive reachability.
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e.To == "" {
			continue
		}
		var importedDir string
		switch {
		case strings.HasPrefix(e.To, "import::"):
			path := strings.TrimPrefix(e.To, "import::")
			if files := ctx.dirIndex[path]; len(files) > 0 {
				importedDir = filepath.Dir(files[0].FilePath)
			} else if last := lastPathComp(path); last != "" {
				if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
					importedDir = filepath.Dir(files[0].FilePath)
				}
			}
		case basetypes.IsExternalSource(e.To):
		default:
			if n := g.GetNode(e.To); n != nil && n.Kind == basetypes.KindFile {
				importedDir = filepath.Dir(n.FilePath)
			}
		}
		if importedDir != "" {
			add(e.SourceFile, importedDir)
		}
	}
}

func (ctx *ResolverContext) findFilesByLastDirComp(last string) []*basetypes.Node {
	var out []*basetypes.Node
	for dir, nodes := range ctx.dirIndex {
		if lastPathComp(dir) == last {
			out = append(out, nodes...)
		}
	}
	return out
}

func lastPathComp(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func extractModulePath(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.PkgName != "" && tn.Source == basetypes.SourceExt {
		return tn.PkgName
	}
	return ""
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
	return r.resolveByName(ctx, e, target)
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
	if last := lastPathComp(path); last != "" {
		for dir, files := range ctx.dirIndex {
			if lastPathComp(dir) == last {
				e.To = files[0].ID
				e.Confidence = 0.7
				e.Origin = basetypes.OriginASTResolved
				return true
			}
		}
	}

	// Downgrade to external if no internal target found.
	e.To = basetypes.ToNode{
		NodeKind: basetypes.KindImport, Name: path, PkgName: path,
		Source: basetypes.SourceExt, IsResolved: true,
	}.ToString()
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

	// Layer 4: global first match (lowest confidence).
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
// Returns the number of edges resolved.
func (r *Resolver) ResolveAllWithContext() int {
	ctx := buildResolverContext(r.graph)
	count := 0
	var batch []graph_store.EdgeReindex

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
