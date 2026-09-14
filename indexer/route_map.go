package indexer

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/emm5317/routemap"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

// enrichRouteMap adds project-level Go route facts after file parsing and before graph enrichment.
func (idx *Indexer) enrichRouteMap(ctx context.Context, absRoot string, relPaths []string) error {
	if idx == nil || idx.prectx == nil || idx.graph == nil {
		return nil
	}
	roots := routeMapModuleRoots(idx.prectx.ModuleIndex, relPaths)
	if len(roots) == 0 {
		return nil
	}
	nodes, err := graph_store.ReadAllNodesStrict(ctx, idx.graph)
	if err != nil {
		return routeMapNonBlockingError(ctx, idx, "routemap graph snapshot failed", err)
	}
	snapshot := newRouteMapSnapshot(nodes)
	if !routeMapShouldRun(idx.config.RouteMapMode, snapshot) {
		return nil
	}
	var routeNodes []*basetypes.Node
	var routeEdges []*basetypes.Edge
	for _, moduleRoot := range roots {
		if err := ctx.Err(); err != nil {
			return err
		}
		result, extractErr := routemap.ExtractRoutes(ctx, routemap.Config{
			ModuleDir:         moduleRoot,
			PackagePattern:    "./...",
			IncludeMiddleware: true,
		})
		if extractErr != nil {
			if idx.logger != nil {
				idx.logger.WarnContext(ctx, "routemap extraction skipped", "module", moduleRoot, "error", extractErr)
			}
			continue
		}
		if idx.logger != nil && len(result.Diagnostics) > 0 {
			idx.logger.WarnContext(ctx, "routemap reported diagnostics", "module", moduleRoot,
				"count", len(result.Diagnostics), "partial", result.Partial)
		}
		for _, route := range result.Routes {
			nodes, edges, ok := idx.routeMapFact(absRoot, moduleRoot, snapshot, route)
			if !ok {
				continue
			}
			routeNodes = append(routeNodes, nodes...)
			routeEdges = append(routeEdges, edges...)
			snapshot.add(nodes)
		}
	}
	if len(routeNodes) == 0 && len(routeEdges) == 0 {
		return nil
	}
	if err := idx.graph.AddBatchContext(ctx, routeNodes, routeEdges); err != nil {
		return routeMapNonBlockingError(ctx, idx, "routemap graph write failed", err)
	}
	return nil
}

func routeMapNonBlockingError(ctx context.Context, idx *Indexer, message string, err error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if idx != nil && idx.logger != nil {
		idx.logger.WarnContext(ctx, message, "error", err)
	}
	return nil
}

func routeMapShouldRun(mode string, snapshot *routeMapSnapshot) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "force":
		return true
	case "off":
		return false
	case "", "auto":
		if snapshot == nil {
			return false
		}
		for _, node := range snapshot.nodes {
			if node == nil || node.Language != basetypes.LanguageGo || node.Meta == nil {
				continue
			}
			eventKind, _ := node.Meta[basetypes.MetaEventKind].(string)
			if eventKind != basetypes.EventKindRoute && eventKind != basetypes.EventKindRouterFact {
				continue
			}
			operation, _ := node.Meta[basetypes.MetaRouterOperation].(string)
			if operation != basetypes.RouterOperationRoute {
				continue
			}
			state, _ := node.Meta[basetypes.MetaRouterResolutionState].(string)
			if state == basetypes.RouterResolutionCandidate || state == basetypes.RouterResolutionDynamic {
				return true
			}
		}
	}
	return false
}

func routeMapModuleRoots(index *moduleindex.Index, relPaths []string) []string {
	if index == nil {
		return nil
	}
	seen := make(map[string]struct{})
	for _, relPath := range relPaths {
		module, ok := index.LookupRelPath(relPath, basetypes.LanguageGo)
		if !ok || module.Ecosystem != "go" || module.Root == "" {
			continue
		}
		root, err := filepath.Abs(module.Root)
		if err == nil {
			seen[root] = struct{}{}
		}
	}
	roots := make([]string, 0, len(seen))
	for root := range seen {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	return roots
}

type routeMapSnapshot struct {
	nodes      []*basetypes.Node
	byRoute    map[string]*basetypes.Node
	byContract map[string]*basetypes.Node
}

func newRouteMapSnapshot(nodes []*basetypes.Node) *routeMapSnapshot {
	snapshot := &routeMapSnapshot{
		nodes:      append([]*basetypes.Node(nil), nodes...),
		byRoute:    make(map[string]*basetypes.Node),
		byContract: make(map[string]*basetypes.Node),
	}
	for _, node := range nodes {
		snapshot.index(node)
	}
	return snapshot
}

func (s *routeMapSnapshot) add(nodes []*basetypes.Node) {
	for _, node := range nodes {
		if node == nil {
			continue
		}
		s.nodes = append(s.nodes, node)
		s.index(node)
	}
}

func (s *routeMapSnapshot) index(node *basetypes.Node) {
	if node == nil || node.Meta == nil {
		return
	}
	if node.Kind == basetypes.KindEvent && node.Meta[basetypes.MetaEventKind] == basetypes.EventKindRoute {
		key := routeMapRouteKey(node.FilePath, node.StartLine, node.Meta)
		s.byRoute[key] = node
	}
	if node.Kind == basetypes.KindContract && node.Meta[basetypes.MetaContractType] == basetypes.ContractHTTP {
		key := routeMapContractKey(node.FilePath, node.StartLine, node.Meta)
		s.byContract[key] = node
	}
}

func (idx *Indexer) routeMapFact(repoRoot, moduleRoot string, snapshot *routeMapSnapshot, route routemap.Route) ([]*basetypes.Node, []*basetypes.Edge, bool) {
	method := strings.ToUpper(strings.TrimSpace(route.Method))
	if method == "" {
		method = "ANY"
	}
	canonicalPath, params := graphrelations.NormalizeRoutePath(route.Path)
	if canonicalPath == "" {
		return nil, nil, false
	}
	relPath, ok := routeMapRepoPath(repoRoot, moduleRoot, route.File)
	if !ok {
		return nil, nil, false
	}
	projectID := idx.projectIDForRelPathLanguage(relPath, basetypes.LanguageGo)
	scopeID, err := idx.scopeIDForProject(projectID)
	if err != nil {
		return nil, nil, false
	}
	filePath := scopedFilePath(relPath)
	owner := snapshot.callableAt(filePath, route.Line, projectID)
	handler := snapshot.findHandler(route.Handler, projectID)
	state, origin := routeMapResolution(route.Confidence)
	handlers := routeMapHandlers(route.Handler)
	middlewares := routeMapMiddleware(route.Middleware)
	meta := routeMapRouteMeta(method, canonicalPath, route, state, origin, handlers, middlewares, params)
	meta[basetypes.MetaRouterScopeID] = nodeID(owner)

	eventKey := routeMapRouteKey(filePath, route.Line, meta)
	event := snapshot.byRoute[eventKey]
	contractID := graphrelations.BuildContractID("http", method, canonicalPath)
	event = mergeRouteMapEvent(event, method, canonicalPath, filePath, route.Line, projectID, scopeID, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID, meta)
	contractMeta := routeMapContractMeta(meta, contractID, handlers, middlewares)
	contractKey := routeMapContractKey(filePath, route.Line, contractMeta)
	contract := snapshot.byContract[contractKey]
	contract = mergeRouteMapContract(contract, contractID, filePath, route.Line, projectID, scopeID, idx.prectx.Repo.RepoPrefix, idx.prectx.Repo.WorkspaceID, contractMeta, handler)

	var edges []*basetypes.Edge
	if owner != nil {
		edges = append(edges, &basetypes.Edge{From: owner.ID, To: event.ID, Kind: basetypes.EdgeEmits,
			SourceFile: filePath, Line: route.Line, Origin: origin})
	}
	if handler != nil && state == basetypes.RouterResolutionResolved {
		edges = append(edges, &basetypes.Edge{From: handler.ID, To: event.ID, Kind: basetypes.EdgeProvides,
			SourceFile: filePath, Line: route.Line, Origin: origin})
		edges = append(edges, &basetypes.Edge{From: handler.ID, To: contract.ID, Kind: basetypes.EdgeProvides,
			SourceFile: filePath, Line: route.Line, Origin: origin, Vias: []string{basetypes.ViaContracts},
			Meta: map[string]any{basetypes.MetaContractID: contractID, basetypes.MetaType: basetypes.ContractHTTP,
				basetypes.MetaRole: "provider"}})
	}
	return []*basetypes.Node{event, contract}, edges, true
}
