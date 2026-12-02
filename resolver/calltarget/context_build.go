package calltarget

import (
	"context"
	"iter"
	"slices"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/parser/basetypes"
)

type resolverContextPurpose uint8

const (
	resolverContextFull resolverContextPurpose = iota
	resolverContextPending
	resolverContextCallback
)

// buildResolverContext builds a context for full resolution from a regular reader.
func buildResolverContext(runCtx context.Context, g graph_store.ContextReader) (*ResolverContext, error) {
	return buildResolverContextFor(runCtx, g, resolverContextFull, nil, false)
}

// buildResolverContextFor builds derived indexes for a single resolution invocation.
func buildResolverContextFor(runCtx context.Context, g graph_store.ContextReader, purpose resolverContextPurpose, previous map[string]resolverLexicalSnapshot, stableSnapshot bool) (*ResolverContext, error) {
	if runCtx == nil {
		return nil, graph_store.ErrNilContext
	}
	full := purpose == resolverContextFull
	graphIndexes := purpose != resolverContextCallback
	ctx := &ResolverContext{
		context:  runCtx,
		nodeByID: make(map[string]*basetypes.Node),
	}
	if graphIndexes {
		edges, err := resolverEdges(runCtx, g)
		if err != nil {
			return nil, err
		}
		ctx.edges = edges
		ctx.initializeGraphIndexes(full)
	} else if _, err := graph_store.ReadAllEdgesStrict(runCtx, g); err != nil {
		return nil, err
	}
	nodes, err := graph_store.ReadAllNodesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	var files, contracts []*basetypes.Node
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ctx.nodeByID[n.ID] = n
		if !graphIndexes {
			continue
		}
		if stableSnapshot {
			switch n.Kind {
			case basetypes.KindFile:
				files = append(files, n)
			case basetypes.KindContract:
				contracts = append(contracts, n)
			}
		}
		if object, ok := n.Meta[basetypes.MetaMemoryLocation].(string); full && ok && object != "" && n.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessBind {
			ctx.referencesByObject[object] = append(ctx.referencesByObject[object], n)
		}
		if n.Name != "" {
			ctx.nodesByName[n.Name] = append(ctx.nodesByName[n.Name], n)
			ctx.indexPHPNodeNames(n)
			if n.UnitID != "" {
				key := n.UnitID + "\x00" + n.Name
				ctx.nodesByUnitAndName[key] = append(ctx.nodesByUnitAndName[key], n)
			}
		}
		if n.Kind == basetypes.KindFile && n.UnitID != "" {
			ctx.filesByUnit[n.UnitID] = append(ctx.filesByUnit[n.UnitID], n)
		}
	}
	fileNodes, err := resolverContextNodes(runCtx, g, basetypes.KindFile, files, stableSnapshot)
	if err != nil {
		return nil, err
	}
	if graphIndexes {
		for n := range fileNodes {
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
	}
	contractNodes, err := resolverContextNodes(runCtx, g, basetypes.KindContract, contracts, stableSnapshot)
	if err != nil {
		return nil, err
	}
	if graphIndexes {
		for n := range contractNodes {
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
	}
	if err := ctx.buildLexicalFacts(previous, purpose); err != nil {
		return nil, err
	}
	if graphIndexes {
		sortResolverContext(ctx)
	}
	// The second file read is redundant only when the backend supplied a stable view.
	var reachabilityFiles iter.Seq[*basetypes.Node]
	if stableSnapshot {
		reachabilityFiles = fileNodes
	}
	if err := ctx.buildReachabilityIndex(g, reachabilityFiles, graphIndexes); err != nil {
		return nil, err
	}
	if err := ctx.buildRelationIndexes(g, stableSnapshot, full); err != nil {
		return nil, err
	}
	if full {
		ctx.reader = resolverContextReader{ctx: ctx}
	}
	if err := runCtx.Err(); err != nil {
		return nil, err
	}
	return ctx, nil
}

// initializeGraphIndexes prepares callsite, adjacency and import indexes for graph resolution.
func (ctx *ResolverContext) initializeGraphIndexes(full bool) {
	ctx.nodesByName = make(map[string][]*basetypes.Node)
	ctx.fileByPath = make(map[string]*basetypes.Node)
	ctx.dirIndex = make(map[string][]*basetypes.Node)
	ctx.depModuleIndex = make(map[string][]depModuleEntry)
	ctx.reachableDirsByFile = make(map[string]map[string]struct{})
	ctx.importAliasesByFile = make(map[importBindingFileKey]map[string]importedSymbol)
	ctx.bindingsByFile = make(map[importBindingFileKey][]graph_store.ImportBinding)
	ctx.bindingsByLocal = make(map[importBindingFileKey]map[string][]graph_store.ImportBinding)
	ctx.nodesByUnitAndName = make(map[string][]*basetypes.Node)
	ctx.filesByUnit = make(map[string][]*basetypes.Node)
	ctx.persistedImportFiles = make(map[importBindingFileKey]struct{})
	ctx.outEdgesByNode = make(map[string][]*basetypes.Edge)
	ctx.inEdgesByNode = make(map[string][]*basetypes.Edge)
	if full {
		ctx.workspaceRepos = make(map[string]map[string]struct{})
		ctx.repoWorkspaces = make(map[string]string)
		ctx.typeParents = make(map[string]map[string]struct{})
		ctx.scopedTypeParents = make(map[string]map[string]struct{})
		ctx.methodSetParents = make(map[string][]methodSetRelation)
		ctx.returnsToByFile = make(map[string][]*basetypes.Edge)
		ctx.referencesByObject = make(map[string][]*basetypes.Node)
		ctx.filteredKeys = make(map[basetypes.EdgeKey]struct{})
		ctx.callCandidateCache = make(map[string]candidatepipeline.Evaluation)
		ctx.retargetedEdges = make(map[*basetypes.Edge]struct{})
	}
	ctx.callsBySite = buildCallsiteIndex(ctx.edges)
	for _, edge := range ctx.edges {
		if edge == nil {
			continue
		}
		ctx.outEdgesByNode[edge.From] = append(ctx.outEdgesByNode[edge.From], edge)
		ctx.inEdgesByNode[edge.To] = append(ctx.inEdgesByNode[edge.To], edge)
		if full && edge.Kind == basetypes.EdgeReturnsTo {
			// Kind and raw file identity stay stable in this context; endpoints use the current pointers.
			ctx.returnsToByFile[edge.SourceFile] = append(ctx.returnsToByFile[edge.SourceFile], edge)
		}
	}
}

// resolverContextNodes reads a kind view or derives it from a stable snapshot.
func resolverContextNodes(ctx context.Context, g graph_store.ContextReader, kind basetypes.NodeKind, nodes []*basetypes.Node, stableSnapshot bool) (iter.Seq[*basetypes.Node], error) {
	if !stableSnapshot {
		return graph_store.ReadNodesByKindStrict(ctx, g, kind)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return slices.Values(nodes), nil
}

// buildRelationIndexes preserves regular reader validation and uses one edge set in a read session.
func (ctx *ResolverContext) buildRelationIndexes(g graph_store.ContextReader, stableSnapshot, full bool) error {
	for _, build := range []func([]*basetypes.Edge){ctx.buildTypeRelationIndex, ctx.buildMethodSetIndex} {
		edges := ctx.edges
		if !stableSnapshot {
			var err error
			edges, err = graph_store.ReadAllEdgesStrict(ctx.context, g)
			if err != nil {
				return err
			}
		}
		if full {
			build(edges)
		}
	}
	return nil
}
