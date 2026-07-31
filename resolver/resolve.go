package resolver

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const unresolvedPrefix = "UNRS::"

type ResolverContext struct {
	nodeByID            map[string]*basetypes.Node
	nodesByName         map[string][]*basetypes.Node
	fileByPath          map[string]*basetypes.Node
	dirIndex            map[string][]*basetypes.Node
	depModuleIndex      map[string][]depModuleEntry
	reachableDirsByFile map[string]map[string]struct{}
	importAliasesByFile map[string]map[string]importedSymbol
	workspaceRepos      map[string]map[string]struct{}
	repoWorkspaces      map[string]string
	typeParents         map[string]map[string]struct{}
	paramCountsByNode   map[string]int
	callsBySite         map[callsiteKey][]*basetypes.Edge
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

func buildResolverContext(g graph_store.Store) *ResolverContext {
	ctx := &ResolverContext{
		nodeByID:            make(map[string]*basetypes.Node),
		nodesByName:         make(map[string][]*basetypes.Node),
		fileByPath:          make(map[string]*basetypes.Node),
		dirIndex:            make(map[string][]*basetypes.Node),
		depModuleIndex:      make(map[string][]depModuleEntry),
		reachableDirsByFile: make(map[string]map[string]struct{}),
		importAliasesByFile: make(map[string]map[string]importedSymbol),
		workspaceRepos:      make(map[string]map[string]struct{}),
		repoWorkspaces:      make(map[string]string),
		typeParents:         make(map[string]map[string]struct{}),
		paramCountsByNode:   make(map[string]int),
	}
	ctx.callsBySite = buildCallsiteIndex(g.AllEdges())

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
		ctx.fileByPath[filepath.ToSlash(n.FilePath)] = n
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
			return r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported)
		}
		if isTypeRelationEdge(e.Kind) {
			if r.resolveTypeRelation(ctx, e, targetName) {
				return true
			}
			return r.resolveSyntheticTypeRelation(ctx, e, tn, targetName)
		}
		if r.resolveBuiltinSymbol(e, tn, targetName) {
			return true
		}
		if e.Kind == basetypes.EdgeArgOf {
			if r.resolveArgOfByCallsite(ctx, e, targetName) {
				return true
			}
			return r.resolveSyntheticUnresolved(ctx, e, tn, targetName)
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
		return r.resolveSyntheticUnresolved(ctx, e, tn, targetName)
	}

	target := strings.TrimPrefix(e.To, unresolvedPrefix)
	if target == "" {
		return false
	}
	return r.resolveByName(ctx, e, target)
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
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if imported, ok := ctx.importedSymbol(e.SourceFile, toNodeSymbolName(tn)); ok {
			oldTo := e.To
			if r.resolveImportedSymbol(ctx, e, imported) || r.resolveUnmatchedImportedSymbol(ctx, e, tn, imported) {
				batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
				count++
				continue
			}
		}
		if !basetypes.IsExternalSource(e.Source) && !basetypes.IsTransientSource(e.Source) {
			continue
		}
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
		if r.resolveArgOfByCallsite(ctx, e, targetName) {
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
		if r.promoteReturnsToByCallsite(ctx, e) {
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
