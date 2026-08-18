package resolver

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/passes"
	"github.com/winezer0/parser/basetypes"
)

const unresolvedPrefix = "UNRS::"

type ResolverContext struct {
	context             context.Context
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

func (ctx *ResolverContext) runContext() context.Context {
	if ctx == nil || ctx.context == nil {
		return context.Background()
	}
	return ctx.context
}

type depModuleEntry struct {
	modulePath string
	node       *basetypes.Node
}

func buildResolverContext(runCtx context.Context, g graph_store.Store) *ResolverContext {
	ctx := &ResolverContext{
		context:             runCtx,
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
	ctx.callsBySite = buildCallsiteIndex(resolverEdges(runCtx, g))

	nodes := graph_store.ReadAllNodesOrZero(runCtx, g)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ctx.nodeByID[n.ID] = n
		if n.Name != "" {
			ctx.nodesByName[n.Name] = append(ctx.nodesByName[n.Name], n)
		}
	}

	for n := range graph_store.ReadNodesByKindOrZero(runCtx, g, basetypes.KindFile) {
		if n == nil || n.FilePath == "" {
			continue
		}
		path := canonicalGraphPath(n.FilePath)
		if current := ctx.fileByPath[path]; current == nil || n.ID < current.ID {
			ctx.fileByPath[path] = n
		}
		dir := canonicalGraphDir(n.FilePath)
		ctx.dirIndex[dir] = append(ctx.dirIndex[dir], n)
	}

	for n := range graph_store.ReadNodesByKindOrZero(runCtx, g, basetypes.KindContract) {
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
	sortResolverContext(ctx)

	for e := range graph_store.ReadEdgesByKindOrZero(runCtx, g, basetypes.EdgeParamOf) {
		if e == nil || e.To == "" {
			continue
		}
		ctx.paramCountsByNode[e.To]++
	}

	ctx.buildReachabilityIndex(g)
	ctx.buildTypeRelationIndex(g)
	return ctx
}

// sortResolverContext makes candidate selection independent of graph storage iteration order.
func sortResolverContext(ctx *ResolverContext) {
	if ctx == nil {
		return
	}
	for name := range ctx.nodesByName {
		sort.SliceStable(ctx.nodesByName[name], func(i, j int) bool {
			return resolverNodeKey(ctx.nodesByName[name][i]) < resolverNodeKey(ctx.nodesByName[name][j])
		})
	}
	for dir := range ctx.dirIndex {
		sort.SliceStable(ctx.dirIndex[dir], func(i, j int) bool {
			return resolverNodeKey(ctx.dirIndex[dir][i]) < resolverNodeKey(ctx.dirIndex[dir][j])
		})
	}
	for repo := range ctx.depModuleIndex {
		sort.SliceStable(ctx.depModuleIndex[repo], func(i, j int) bool {
			left, right := ctx.depModuleIndex[repo][i], ctx.depModuleIndex[repo][j]
			if left.modulePath != right.modulePath {
				return left.modulePath < right.modulePath
			}
			return resolverNodeKey(left.node) < resolverNodeKey(right.node)
		})
	}
	for site := range ctx.callsBySite {
		sort.SliceStable(ctx.callsBySite[site], func(i, j int) bool {
			return resolverEdgeKey(ctx.callsBySite[site][i]) < resolverEdgeKey(ctx.callsBySite[site][j])
		})
	}
}

// resolverNodeKey returns a stable ordering key for resolver candidates.
func resolverNodeKey(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ID + "\x00" + string(node.Kind) + "\x00" + canonicalGraphPath(node.FilePath)
}

// resolverEdgeKey returns a stable ordering key for same-callsite dataflow edges.
func resolverEdgeKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind) + "\x00" + edge.SourceFile + "\x00" + strconv.Itoa(edge.Line) + "\x00" + edge.Source + "\x00" + edge.Origin
}

// resolverEdges returns a stable graph-wide edge snapshot for resolver passes.
func resolverEdges(runCtx context.Context, g graph_store.Store) []*basetypes.Edge {
	if g == nil {
		return nil
	}
	edges := graph_store.ReadAllEdgesOrZero(runCtx, g)
	sort.SliceStable(edges, func(i, j int) bool {
		return resolverEdgeKey(edges[i]) < resolverEdgeKey(edges[j])
	})
	return edges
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
			if imported, ok := ctx.importedSymbol(e.SourceFile, tn.PkgName); ok {
				// Resolve package-qualified references through the import binding
				// before applying stdlib classification. The local package alias
				// "unsafe" must not shadow its full project import path.
				imported.name = targetName
				if r.resolveImportedSymbol(ctx, e, imported) {
					return true
				}
				if imported.importPath != "" {
					tn.PkgName = imported.importPath
				}
			}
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
	dir = canonicalGraphPath(dir)
	importPath = canonicalGraphPath(importPath)
	return dir == importPath || strings.HasSuffix(dir, "/"+importPath)
}

func (r *Resolver) ResolveAllWithContext() int {
	runCtx := r.runContext()
	ctx := buildResolverContext(runCtx, r.graph)
	edges := resolverEdges(runCtx, r.graph)
	count := 0
	var batch []graph_store.EdgeReindex
	for _, e := range edges {
		if err := runCtx.Err(); err != nil {
			return count
		}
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
	for _, e := range edges {
		if err := runCtx.Err(); err != nil {
			return count
		}
		if e.Kind != basetypes.EdgeCalls {
			continue
		}
		tn := basetypes.ParseUnifiedNodeID(e.To)
		if shouldPreserveResolvedExternalCall(e, tn) {
			continue
		}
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
		oldTo := e.To
		if r.resolveImportedCall(ctx, e, tn) {
			batch = append(batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			count++
		}
	}
	for _, e := range edges {
		if e.Kind != basetypes.EdgeCalls || !shouldResolveReceiverCall(ctx, e) {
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
	for _, e := range edges {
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
	for _, e := range edges {
		if e.Kind != basetypes.EdgeReturnsTo || e.Origin != basetypes.OriginTextMatched {
			continue
		}
		if r.promoteReturnsToByCallsite(ctx, e) {
			count++
		}
	}
	count += r.resolveUnresolvedFromEdges(ctx)
	if len(batch) > 0 {
		if err := r.graph.ReindexEdgesContext(runCtx, batch); err != nil {
			return count
		}
	}
	clearResolvedParserMetaAll(edges)
	passes.NormalizeExternalCallProvenance(runCtx, r.graph)
	return count
}

var _ = sync.WaitGroup{}
