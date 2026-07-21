package resolver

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
	importAliasesByFile map[string]map[string]importedSymbol
	workspaceRepos      map[string]map[string]struct{}
	repoWorkspaces      map[string]string
	typeParents         map[string]map[string]struct{}
	paramCountsByNode   map[string]int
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
		importAliasesByFile: make(map[string]map[string]importedSymbol),
		workspaceRepos:      make(map[string]map[string]struct{}),
		repoWorkspaces:      make(map[string]string),
		typeParents:         make(map[string]map[string]struct{}),
		paramCountsByNode:   make(map[string]int),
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

	for e := range g.EdgesByKind(basetypes.EdgeParamOf) {
		if e == nil || e.To == "" {
			continue
		}
		ctx.paramCountsByNode[e.To]++
	}

	ctx.buildReachabilityIndex(g)
	ctx.buildTypeRelationIndex(g)
	return ctx
}

func (r *Resolver) resolveEdge(ctx *ResolverContext, e *basetypes.Edge) bool {
	tn := basetypes.ParseUnifiedNodeID(e.To)
	targetName := toNodeSymbolName(tn)
	if targetName != "" && !tn.IsResolved {
		if imported, ok := ctx.importedSymbol(e.SourceFile, targetName); ok {
			if r.resolveImportedSymbol(ctx, e, imported) {
				return true
			}
			return r.resolveUnmatchedImportedSymbol(e, tn, imported)
		}
		if isTypeRelationEdge(e.Kind) {
			return r.resolveTypeRelation(ctx, e, targetName)
		}
		if r.resolveBuiltinSymbol(e, tn, targetName) {
			return true
		}
		if e.Kind == basetypes.EdgeArgOf {
			if r.resolveArgOfByCallsite(e, targetName) {
				return true
			}
			return r.resolveSyntheticUnresolved(e, tn, targetName)
		}
		if e.Kind == basetypes.EdgeCalls && hasReceiverHint(e) {
			if r.resolveReceiverCall(ctx, e, targetName) {
				return true
			}
			if edgeReceiverType(e) != "" {
				return r.resolveUnmatchedReceiverCall(e, tn, targetName)
			}
		}
		if tn.PkgName != "" {
			if r.resolveImportedCall(ctx, e, tn) {
				return true
			}
		}
		if e.Kind == basetypes.EdgeCalls && r.resolveImplicitReceiverCall(ctx, e, targetName) {
			return true
		}
		if r.resolveByName(ctx, e, targetName) {
			return true
		}
		return r.resolveSyntheticUnresolved(e, tn, targetName)
	}

	target := strings.TrimPrefix(e.To, unresolvedPrefix)
	if target == "" {
		return false
	}
	return r.resolveByName(ctx, e, target)
}

// resolveImportedSymbol 按导入边的精确目标文件解析别名符号。
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	if targetFile == nil || targetFile.FilePath == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
	for _, candidate := range candidates {
		if candidate == nil || candidate.FilePath != targetFile.FilePath {
			continue
		}
		if candidate.Kind != basetypes.KindFunction && candidate.Kind != basetypes.KindMethod {
			continue
		}
		edge.To = candidate.ID
		edge.Confidence = 0.95
		edge.Origin = basetypes.OriginASTResolved
		return true
	}
	return false
}

// resolveUnmatchedImportedSymbol 保留权威 import alias，避免回退到本地同名符号。
func (r *Resolver) resolveUnmatchedImportedSymbol(edge *basetypes.Edge, target basetypes.ToNode, imported importedSymbol) bool {
	target.Name = imported.name
	if target.Method != "" {
		target.Method = imported.name
	}
	if imported.importPath != "" {
		target.PkgName = imported.importPath
	}
	if basetypes.IsExternalSource(imported.source) {
		target.IsResolved = true
		edge.To = target.ToNodeID()
		edge.Source = basetypes.NormalizeImportSource(imported.source)
		edge.Confidence = 0.7
		edge.Origin = basetypes.OriginASTInferred
		return true
	}
	return r.resolveSyntheticUnresolved(edge, target, imported.name)
}

func (r *Resolver) resolveByName(ctx *ResolverContext, e *basetypes.Edge, target string) bool {
	candidates := append([]*basetypes.Node(nil), ctx.nodesByName[target]...)
	if len(candidates) == 0 {
		return false
	}
	caller := r.callerNode(ctx, e)
	callerRepo := callerPkgName(caller)
	callerFile := callerFilePath(caller, e)
	candidates = filterCallCandidates(ctx, e, candidates, languageHint(e, caller))
	if len(candidates) == 0 {
		return false
	}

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
					annotateCandidateMeta(e, candidates, "resolve_by_name_workspace")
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
		annotateCandidateMeta(e, candidates, "resolve_by_name_fallback")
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
	if e.Kind == basetypes.EdgeCalls && edgeReceiverType(e) != "" {
		if r.resolveReceiverCall(ctx, e, methodName) {
			return true
		}
		return r.resolveUnmatchedReceiverCall(e, tn, methodName)
	}
	candidates := ctx.nodesByName[methodName]
	if len(candidates) == 0 {
		return false
	}
	callerNode := r.callerNode(ctx, e)
	callerRepo := callerPkgName(callerNode)
	importPath := tn.PkgName
	candidates = filterCallCandidates(ctx, e, candidates, languageHint(e, callerNode))
	if len(candidates) == 0 {
		return false
	}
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
				annotateCandidateMeta(e, candidates, "resolve_imported_call_repo_fallback")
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
					annotateCandidateMeta(e, candidates, "resolve_imported_call_workspace")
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
					annotateCandidateMeta(e, candidates, "resolve_imported_call_workspace_fallback")
					return true
				}
			}
			return false
		}
	}
	e.To = candidates[0].ID
	e.Confidence = 0.5
	e.Origin = basetypes.OriginTextMatched
	annotateCandidateMeta(e, candidates, "resolve_imported_call_fallback")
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
		if e.Kind == basetypes.EdgeImports {
			continue
		}
		if !strings.HasPrefix(e.To, unresolvedPrefix) && !isCanonicalUnresolvedTarget(e.To) {
			continue
		}
		if r.removeDuplicateResolvedTypeEdge(ctx, e) {
			count++
			continue
		}
		if r.removeDuplicateConstructorCall(ctx, e) {
			count++
			continue
		}
		oldTo := e.To
		if r.resolveEdge(ctx, e) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		if !basetypes.IsExternalSource(e.Source) && !basetypes.IsTransientSource(e.Source) {
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if !tn.IsResolved {
			continue
		}
		if shouldPreserveResolvedExternalCall(e, tn) {
			continue
		}
		oldTo := e.To
		if r.resolveImportedCall(ctx, e, tn) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeCalls || e.Origin != basetypes.OriginTextMatched {
			continue
		}
		targetName := resolvedEdgeTargetName(ctx, e)
		oldTo := e.To
		if r.resolveReceiverCall(ctx, e, targetName) || r.resolveImplicitReceiverCall(ctx, e, targetName) {
			if e.To != oldTo {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			}
			count++
		}
	}
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeArgOf {
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		targetName := resolvedEdgeTargetName(ctx, e)
		if targetName == "" {
			targetName = toNodeSymbolName(tn)
		}
		oldTo := e.To
		if r.resolveArgOfByCallsite(e, targetName) {
			if e.To != oldTo {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			}
			count++
		}
	}
	for _, e := range r.graph.AllEdges() {
		if e.Kind != basetypes.EdgeReturnsTo || e.Origin != basetypes.OriginTextMatched {
			continue
		}
		if r.promoteReturnsToByCallsite(e) {
			count++
		}
	}
	count += r.resolveUnresolvedFromEdges(ctx)
	if len(batch) > 0 {
		r.graph.ReindexEdges(batch)
	}
	clearResolvedParserMetaAll(r.graph.AllEdges())
	return count
}

var _ = sync.WaitGroup{}
