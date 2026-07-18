package resolver3

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const unresolvedPrefix = "UNRS::"

type ResolverContext struct {
	nodeByID            map[string]*basetypes.Node
	nodesByName         map[string][]*basetypes.Node
	dirIndex            map[string][]*basetypes.Node
	depModuleIndex      map[string][]depModuleEntry
	reachableDirsByFile map[string]map[string]struct{}
	workspaceRepos      map[string]map[string]struct{}
	repoWorkspaces      map[string]string
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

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

	for n := range g.NodesByKind(basetypes.KindFile) {
		if n == nil || n.FilePath == "" {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		ctx.dirIndex[dir] = append(ctx.dirIndex[dir], n)
	}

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
		ctx.depModuleIndex[repo] = append(ctx.depModuleIndex[repo], depModuleEntry{modulePath: mp, node: n})
	}

	ctx.buildReachabilityIndex(g)
	return ctx
}

func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	if importPath, ok := parseImportTarget(e.To); ok {
		return r.resolveImport(ctx, e, importPath)
	}
	target := strings.TrimPrefix(e.To, unresolvedPrefix)
	if target == "" {
		if importPath, ok := parseImportTarget(e.To); ok {
			return r.resolveImport(ctx, e, importPath)
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if tn.IsResolved || tn.Name == "" {
			return false
		}
		if tn.PkgName != "" && (tn.Method != "" || tn.Name != "") {
			if r.resolveImportedCall(ctx, e, tn) {
				return true
			}
		}
		return r.resolveByName(ctx, e, tn.Name)
	}

	if strings.HasPrefix(target, "import::") {
		return r.resolveImport(ctx, e, strings.TrimPrefix(target, "import::"))
	}
	if tn := basetypes.ParseUnifiedNodeID(e.To); tn.PkgName != "" && (tn.Method != "" || tn.Name != "") {
		if r.resolveImportedCall(ctx, e, tn) {
			return true
		}
	}
	return r.resolveByName(ctx, e, target)
}

func (r *Resolver) resolveImport(ctx *ResolverContext, e *basetypes.Edge, importPath string) bool {
	if importPath == "" {
		return false
	}
	if files := ctx.dirIndex[importPath]; len(files) > 0 {
		e.To = files[0].ID
		e.Confidence = 0.9
		e.Origin = basetypes.OriginASTResolved
		return true
	}
	if last := lastPathComp(importPath); last != "" {
		if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
			e.To = files[0].ID
			e.Confidence = 0.8
			e.Origin = basetypes.OriginASTResolved
			return true
		}
	}
	return false
}

func (r *Resolver) resolveByName(ctx *ResolverContext, e *basetypes.Edge, target string) bool {
	candidates := append([]*basetypes.Node(nil), ctx.nodesByName[target]...)
	if len(candidates) == 0 {
		return false
	}
	caller := r.callerNode(ctx, e)
	callerRepo := callerPkgName(caller)
	callerFile := callerFilePath(caller, e)

	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })

	for _, c := range candidates {
		if c == nil || (c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod) {
			continue
		}
		if callerRepo != "" && pkgName(c) == callerRepo {
			e.To = c.ID
			e.Confidence = 0.95
			e.Origin = basetypes.OriginASTResolved
			return true
		}
	}
	if dirs := ctx.reachableDirsByFile[callerFile]; len(dirs) > 0 {
		for _, c := range candidates {
			if c == nil || c.FilePath == "" {
				continue
			}
			dir := filepath.ToSlash(filepath.Dir(c.FilePath))
			if _, ok := dirs[dir]; ok {
				e.To = c.ID
				e.Confidence = 0.85
				e.Origin = basetypes.OriginASTResolved
				return true
			}
		}
	}
	if r.workspaceMembership != nil && callerRepo != "" {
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
				if r.workspaceMembership(cRepo) == callerWS {
					e.To = c.ID
					e.Confidence = 0.6
					e.Origin = basetypes.OriginTextMatched
					return true
				}
			}
			return false
		}
	}
	for _, c := range candidates {
		if c == nil || (c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod) {
			continue
		}
		e.To = c.ID
		e.Confidence = 0.5
		e.Origin = basetypes.OriginTextMatched
		return true
	}
	return false
}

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
	callerFile := callerFilePath(callerNode, e)
	if dirs := ctx.reachableDirsByFile[callerFile]; len(dirs) > 0 {
		for _, c := range candidates {
			if c.FilePath == "" {
				continue
			}
			dir := filepath.ToSlash(filepath.Dir(c.FilePath))
			if _, ok := dirs[dir]; ok {
				e.To = c.ID
				e.Confidence = 0.82
				e.Origin = basetypes.OriginASTResolved
				return true
			}
		}
	}
	if callerRepo != "" {
		for _, c := range candidates {
			if c.RepoPrefix == callerRepo || c.PkgName == callerRepo {
				e.To = c.ID
				e.Confidence = 0.7
				e.Origin = basetypes.OriginTextMatched
				return true
			}
		}
	}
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
				if r.workspaceMembership(cRepo) == callerWS {
					e.To = c.ID
					e.Confidence = 0.6
					e.Origin = basetypes.OriginTextMatched
					return true
				}
			}
		}
	}
	if r.workspaceMembership != nil && callerRepo != "" {
		callerWS := r.workspaceMembership(callerRepo)
		if callerWS != "" {
			for _, c := range candidates {
				cRepo := c.RepoPrefix
				if cRepo == "" {
					cRepo = c.PkgName
				}
				if r.workspaceMembership(cRepo) == callerWS {
					e.To = c.ID
					e.Confidence = 0.5
					e.Origin = basetypes.OriginTextMatched
					return true
				}
			}
			return false
		}
	}
	e.To = candidates[0].ID
	e.Confidence = 0.5
	e.Origin = basetypes.OriginTextMatched
	return true
}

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

func dirMatchesImport(dir, importPath string) bool {
	dir = filepath.ToSlash(dir)
	importPath = filepath.ToSlash(importPath)
	return dir == importPath || strings.HasSuffix(dir, "/"+importPath)
}

func (r *Resolver) ResolveAllWithContext() int {
	ctx := buildResolverContext(r.graph)
	count := 0
	var batch []graph_store.EdgeReindex
	for _, e := range r.graph.AllEdges() {
		if !strings.HasPrefix(e.To, unresolvedPrefix) && !isCanonicalUnresolvedTarget(e.To) {
			if _, ok := parseImportTarget(e.To); !ok {
				continue
			}
		}
		oldTo := e.To
		if r.resolveEdge(ctx, e) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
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
	count += r.resolveModuleLinks(ctx)
	return count
}

func (r *Resolver) resolveModuleLinks(ctx *ResolverContext) int {
	count := 0
	var batch []graph_store.EdgeReindex
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeImports {
			continue
		}
		importPath := strings.TrimPrefix(e.To, "ext::import::")
		if importPath == e.To {
			if parsed, ok := parseImportTarget(e.To); ok && basetypes.IsExternalSource(e.Source) {
				importPath = parsed
			} else {
				continue
			}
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
	return parseModulePath(id)
}

var _ = sync.WaitGroup{}
