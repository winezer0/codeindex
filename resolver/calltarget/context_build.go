package calltarget

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/parser/basetypes"
)

type resolverContextPurpose uint8

const (
	resolverContextFull resolverContextPurpose = iota
	resolverContextPending
)

// buildResolverContext builds a context for full resolution from a regular reader.
func buildResolverContext(runCtx context.Context, g graph_store.ContextReader) (*ResolverContext, error) {
	return buildResolverContextFor(runCtx, g, resolverContextFull, nil)
}

// buildResolverContextFor builds derived indexes for a single resolution invocation.
func buildResolverContextFor(runCtx context.Context, g graph_store.ContextReader, purpose resolverContextPurpose, previous map[string]resolverLexicalSnapshot) (*ResolverContext, error) {
	if runCtx == nil {
		return nil, graph_store.ErrNilContext
	}
	full := purpose == resolverContextFull
	ctx := &ResolverContext{
		context:              runCtx,
		nodeByID:             make(map[string]*basetypes.Node),
		nodesByName:          make(map[string][]*basetypes.Node),
		fileByPath:           make(map[string]*basetypes.Node),
		dirIndex:             make(map[string][]*basetypes.Node),
		depModuleIndex:       make(map[string][]depModuleEntry),
		reachableDirsByFile:  make(map[string]map[string]struct{}),
		importAliasesByFile:  make(map[importBindingFileKey]map[string]importedSymbol),
		bindingsByFile:       make(map[importBindingFileKey][]graph_store.ImportBinding),
		bindingsByLocal:      make(map[importBindingFileKey]map[string][]graph_store.ImportBinding),
		nodesByUnitAndName:   make(map[string][]*basetypes.Node),
		filesByUnit:          make(map[string][]*basetypes.Node),
		persistedImportFiles: make(map[importBindingFileKey]struct{}),
		outEdgesByNode:       make(map[string][]*basetypes.Edge),
		inEdgesByNode:        make(map[string][]*basetypes.Edge),
	}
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
	edges, err := resolverEdges(runCtx, g)
	if err != nil {
		return nil, err
	}
	ctx.callsBySite = buildCallsiteIndex(edges)
	ctx.edges = edges
	for _, edge := range edges {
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
	nodes, err := graph_store.ReadAllNodesStrict(runCtx, g)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		if n == nil {
			continue
		}
		ctx.nodeByID[n.ID] = n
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
	fileNodes, err := graph_store.ReadNodesByKindStrict(runCtx, g, basetypes.KindFile)
	if err != nil {
		return nil, err
	}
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
	contractNodes, err := graph_store.ReadNodesByKindStrict(runCtx, g, basetypes.KindContract)
	if err != nil {
		return nil, err
	}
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
	if err := ctx.buildLexicalFacts(previous, purpose); err != nil {
		return nil, err
	}
	sortResolverContext(ctx)
	if err := ctx.buildReachabilityIndex(g); err != nil {
		return nil, err
	}
	if full {
		if err := ctx.buildTypeRelationIndex(g); err != nil {
			return nil, err
		}
		if err := ctx.buildMethodSetIndex(g); err != nil {
			return nil, err
		}
		ctx.reader = resolverContextReader{ctx: ctx}
	} else {
		// Preserve strict reads on regular readers, including failures after the initial scan.
		for range 2 {
			if _, err := graph_store.ReadAllEdgesStrict(runCtx, g); err != nil {
				return nil, err
			}
		}
	}
	if err := runCtx.Err(); err != nil {
		return nil, err
	}
	return ctx, nil
}
