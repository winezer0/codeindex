// Package graphstats computes bounded graph quality and health distributions.
package graphstats

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

const queryLimit = 100000

// Filter selects graph scope and package constraints.
type Filter struct {
	WorkspaceID, RepoPrefix, ProjectID, ScopeID string
	Packages                                    []string
	Budget                                      querypolicy.Budget
}

// Result contains supplemental graph quality and health metrics.
type Result struct {
	EdgeKinds, EdgeOrigins, EdgeResolutionStates, EdgeResolutionSources, NodeResolutionStates map[string]int
	TopPackages, TopFiles, TopPackageEdges                                                    map[string]int
	UnresolvedEdgeKinds, TopUnresolvedPackages, TopUnresolvedFiles                            map[string]int
	PackageCount, SourceNodeCount, SinkNodeCount, IsolatedNodeCount                           int
	InternalPackageCount, StdlibCallPackageCount, DependencyCallPackageCount                  int
	PackageStatsExact                                                                         bool
	ResolvedEdgeCount, UnresolvedEdgeCount                                                    int
	CandidateEvidenceEdgeCount, ResolvedCandidateEvidenceCount, SpeculativeResolvedEdgeCount  int
	SelectionCandidateResidueCount, AuditCandidateEvidenceCount                               int
	VirtualTargetCount, EdgeQualityTotal                                                      int
	CallEdgeTotal, ResolvedCallEdgeCount, UnresolvedCallEdgeCount                             int
	ExactCatalogResolvedCount, CallableFallbackResolvedCount                                  int
	EdgeQualityExact                                                                          bool
	Truncation                                                                                graphquery.Truncation
}

// Query computes supplemental statistics directly from native graph values.
func Query(ctx context.Context, reader graph_store.ContextStructuredQueryReader, filter Filter) (Result, error) {
	budget := filter.Budget.WithDefaults(querypolicy.Budget{MaxNodes: queryLimit, MaxEdges: queryLimit})
	nodes, err := queryNodes(ctx, reader, filter, budget.MaxNodes+1)
	if err != nil {
		return Result{}, err
	}
	edges, err := batchquery.QueryEdges(ctx, reader, batchquery.EdgeRequest{
		WorkspaceID: filter.WorkspaceID, RepoPrefix: filter.RepoPrefix, ProjectID: filter.ProjectID,
		ScopeID: filter.ScopeID, Packages: filter.Packages, Limit: budget.MaxEdges + 1,
	})
	if err != nil {
		return Result{}, err
	}
	nodeScanned, edgeScanned := len(nodes), len(edges)
	nodeOverflow, edgeOverflow := nodeScanned > budget.MaxNodes, edgeScanned > budget.MaxEdges
	if nodeOverflow {
		nodes = nodes[:budget.MaxNodes]
	}
	if edgeOverflow {
		edges = edges[:budget.MaxEdges]
	}
	result := Result{
		EdgeKinds:             countEdges(edges, func(edge *basetypes.Edge) string { return display(string(edge.Kind)) }),
		EdgeOrigins:           countEdges(edges, func(edge *basetypes.Edge) string { return display(edge.Origin) }),
		EdgeResolutionStates:  countEdges(edges, func(edge *basetypes.Edge) string { return display(edgeState(edge)) }),
		EdgeResolutionSources: countResolvedEdgeSources(edges),
		NodeResolutionStates:  countNodes(nodes, func(node *basetypes.Node) string { return basetypes.ResolutionStateName(node.ResolutionState) }),
	}
	nodesByID := indexNodes(nodes)
	result.UnresolvedEdgeKinds, result.TopUnresolvedPackages, result.TopUnresolvedFiles = unresolvedEdgeStats(edges, nodesByID)
	quality, exact, err := queryEdgeQuality(ctx, reader, filter, edges, !edgeOverflow)
	if err != nil {
		return Result{}, err
	}
	applyEdgeQuality(&result, quality, exact)
	result.VirtualTargetCount = countVirtualTargets(edges)
	result.TopPackages, _ = topNodes(nodes, func(node *basetypes.Node) string { return node.PkgName })
	_, result.TopPackageEdges = topPackageGraphStats(nodes, edges, nodesByID)
	bindings, bindingsExact, err := queryImportBindings(ctx, reader, filter)
	if err != nil {
		return Result{}, err
	}
	result.InternalPackageCount, result.StdlibCallPackageCount, result.DependencyCallPackageCount = packageCounts(nodes, edges, bindings)
	result.PackageCount = result.InternalPackageCount + result.StdlibCallPackageCount + result.DependencyCallPackageCount
	result.PackageStatsExact = !nodeOverflow && !edgeOverflow && bindingsExact
	result.TopFiles, _ = topNodes(nodes, func(node *basetypes.Node) string { return node.FilePath })
	result.SourceNodeCount, result.SinkNodeCount, result.IsolatedNodeCount = health(nodes, edges)
	result.Truncation = graphquery.Truncation{Truncated: nodeOverflow || edgeOverflow, ScannedNodes: nodeScanned, ScannedEdges: edgeScanned}
	if nodeOverflow {
		result.Truncation.Reasons = append(result.Truncation.Reasons, graphquery.TruncationMaxNodes)
	}
	if edgeOverflow {
		result.Truncation.Reasons = append(result.Truncation.Reasons, graphquery.TruncationMaxEdges)
	}
	return result, ctx.Err()
}

func countVirtualTargets(edges []*basetypes.Edge) int {
	targets := make(map[string]struct{})
	for _, edge := range edges {
		if edge != nil && basetypes.IsUnresolvedTarget(edge.To) {
			targets[edge.To] = struct{}{}
		}
	}
	return len(targets)
}

// packageCounts partitions local packages and external packages observed by calls or imports.
func packageCounts(nodes []*basetypes.Node, edges []*basetypes.Edge, bindings []graph_store.ImportBinding) (int, int, int) {
	byID, internal := make(map[string]*basetypes.Node), make(map[string]struct{})
	for _, node := range nodes {
		if node == nil {
			continue
		}
		byID[node.ID] = node
		if node.PkgName != "" && !basetypes.IsExternalNode(node) {
			internal[node.PkgName] = struct{}{}
		}
	}
	stdlib, dependency := make(map[string]struct{}), make(map[string]struct{})
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := byID[edge.To]
		pkgName := ""
		class := edge.TargetModuleClass
		if target != nil {
			pkgName = target.PkgName
			if class == basetypes.ModuleUnknown {
				class = target.ModuleClass
			}
		}
		if pkgName == "" {
			pkgName = basetypes.ToNodeFromID(edge.To).PkgName
		}
		if pkgName == "" {
			continue
		}
		if _, local := internal[pkgName]; local {
			continue
		}
		switch class {
		case basetypes.ModuleStandardLibrary:
			stdlib[pkgName] = struct{}{}
		case basetypes.ModuleDependency:
			dependency[pkgName] = struct{}{}
		}
	}
	for _, binding := range bindings {
		pkgName := binding.ImportPath
		if pkgName == "" {
			continue
		}
		switch binding.ModuleClass {
		case basetypes.ModuleStandardLibrary:
			stdlib[pkgName] = struct{}{}
		case basetypes.ModuleDependency:
			dependency[pkgName] = struct{}{}
		}
	}
	for pkg := range stdlib {
		delete(dependency, pkg)
	}
	return len(internal), len(stdlib), len(dependency)
}

func queryImportBindings(ctx context.Context, reader graph_store.ContextStructuredQueryReader, filter Filter) ([]graph_store.ImportBinding, bool, error) {
	scopeReader, scopesOK := reader.(graph_store.ContextProjectScopeReader)
	bindingReader, bindingsOK := reader.(graph_store.ScopedImportBindingSnapshotReader)
	if !scopesOK || !bindingsOK {
		return nil, false, nil
	}
	projects, err := scopeReader.ListProjectScopesContext(ctx)
	if err != nil {
		return nil, false, err
	}
	bindings := make([]graph_store.ImportBinding, 0)
	for _, project := range projects {
		if !matchesScope(project, filter) {
			continue
		}
		codeScope := scope.CodeScope{
			WorkspaceID: project.WorkspaceID, RepoPrefix: project.RepoPrefix,
			ProjectID: project.ProjectID, ScopeID: project.ScopeID,
		}
		if scope.ValidateCodeScope(codeScope) != nil {
			continue
		}
		rows, readErr := bindingReader.ListAllImportBindingsInScopeContext(ctx, codeScope)
		if readErr != nil {
			return nil, false, readErr
		}
		bindings = append(bindings, rows...)
	}
	return bindings, true, nil
}

func matchesScope(project graph_store.ProjectScope, filter Filter) bool {
	return (filter.WorkspaceID == "" || project.WorkspaceID == filter.WorkspaceID) &&
		(filter.RepoPrefix == "" || project.RepoPrefix == filter.RepoPrefix) &&
		(filter.ProjectID == "" || project.ProjectID == filter.ProjectID) &&
		(filter.ScopeID == "" || project.ScopeID == filter.ScopeID)
}

func queryEdgeQuality(ctx context.Context, reader graph_store.ContextStructuredQueryReader, filter Filter, fallback []*basetypes.Edge, fallbackExact bool) (graph_store.EdgeQualityStats, bool, error) {
	if exactReader, ok := reader.(graph_store.ContextEdgeQualityStatsReader); ok {
		quality, err := exactReader.EdgeQualityStatsQueryContext(ctx, edgeQuery(filter))
		return quality, err == nil, err
	}
	return graph_store.SummarizeEdgeQuality(fallback), fallbackExact, nil
}

func edgeQuery(filter Filter) graph_store.EdgeQuery {
	return graph_store.EdgeQuery{
		Packages: filter.Packages, RepoPrefixes: optional(filter.RepoPrefix), WorkspaceIDs: optional(filter.WorkspaceID),
		ProjectIDs: optional(filter.ProjectID), ScopeIDs: optional(filter.ScopeID),
	}
}

func applyEdgeQuality(result *Result, quality graph_store.EdgeQualityStats, exact bool) {
	result.EdgeQualityTotal = quality.TotalEdgeCount
	result.ResolvedEdgeCount = quality.ResolvedEdgeCount
	result.UnresolvedEdgeCount = quality.UnresolvedEdgeCount
	result.CandidateEvidenceEdgeCount = quality.CandidateEvidenceEdgeCount
	result.ResolvedCandidateEvidenceCount = quality.ResolvedCandidateEvidenceCount
	result.SelectionCandidateResidueCount = quality.SelectionCandidateResidueCount
	result.AuditCandidateEvidenceCount = quality.AuditCandidateEvidenceCount
	result.SpeculativeResolvedEdgeCount = quality.SpeculativeResolvedEdgeCount
	result.VirtualTargetCount = quality.VirtualUnresolvedTargetCount
	result.CallEdgeTotal = quality.CallEdgeCount
	result.ResolvedCallEdgeCount = quality.ResolvedCallEdgeCount
	result.UnresolvedCallEdgeCount = quality.UnresolvedCallEdgeCount
	result.ExactCatalogResolvedCount = quality.ExactCatalogResolvedCount
	result.CallableFallbackResolvedCount = quality.CallableFallbackResolvedCount
	result.EdgeQualityExact = exact
}

const (
	ResolutionSourceExactCatalog     = graph_store.EdgeResolutionSourceExactCatalog
	ResolutionSourceCallableFallback = graph_store.EdgeResolutionSourceCallableFallback
	ResolutionSourceOther            = graph_store.EdgeResolutionSourceOther
)

// edgeResolutionSource classifies the authoritative source of resolved call edges.
func edgeResolutionSource(edge *basetypes.Edge) string {
	return graph_store.EdgeResolutionSource(edge)
}

// countResolvedEdgeSources partitions only edges with concrete targets.
func countResolvedEdgeSources(edges []*basetypes.Edge) map[string]int {
	result := make(map[string]int)
	for _, edge := range edges {
		if edge != nil && !repoutils.IsUnresolvedTarget(edge.To) {
			result[edgeResolutionSource(edge)]++
		}
	}
	return result
}

// queryNodes executes the native structured node query.
func queryNodes(ctx context.Context, reader graph_store.ContextStructuredQueryReader, filter Filter, limit int) ([]*basetypes.Node, error) {
	return reader.QueryNodesContext(ctx, graph_store.NodeQuery{
		Packages: filter.Packages, RepoPrefixes: optional(filter.RepoPrefix), WorkspaceIDs: optional(filter.WorkspaceID),
		ProjectIDs: optional(filter.ProjectID), ScopeIDs: optional(filter.ScopeID), Limit: limit,
	})
}

// edgeState returns the canonical persisted-edge target state.
func edgeState(edge *basetypes.Edge) string {
	return basetypes.ResolutionStateName(basetypes.EffectiveEdgeResolutionState(edge))
}

// health computes graph degree metrics.
func health(nodes []*basetypes.Node, edges []*basetypes.Edge) (int, int, int) {
	inDegree, outDegree := make(map[string]int), make(map[string]int)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		outDegree[edge.From]++
		inDegree[edge.To]++
	}
	sources, sinks, isolated := 0, 0, 0
	for _, node := range nodes {
		if node == nil {
			continue
		}
		incoming, outgoing := inDegree[node.ID], outDegree[node.ID]
		if incoming == 0 {
			sources++
		}
		if outgoing == 0 {
			sinks++
		}
		if incoming == 0 && outgoing == 0 {
			isolated++
		}
	}
	return sources, sinks, isolated
}

// indexNodes maps graph node IDs for edge-owner statistics.
func indexNodes(nodes []*basetypes.Node) map[string]*basetypes.Node {
	result := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil && node.ID != "" {
			result[node.ID] = node
		}
	}
	return result
}

// unresolvedEdgeStats groups unresolved edges by kind and source location.
func unresolvedEdgeStats(edges []*basetypes.Edge, nodesByID map[string]*basetypes.Node) (map[string]int, map[string]int, map[string]int) {
	kinds, packages, files := make(map[string]int), make(map[string]int), make(map[string]int)
	for _, edge := range edges {
		if edge == nil || edgeState(edge) != string(querypolicy.StateUnresolved) {
			continue
		}
		kinds[display(string(edge.Kind))]++
		source := nodesByID[edge.From]
		if source == nil {
			continue
		}
		if source.PkgName != "" {
			packages[source.PkgName]++
		}
		if source.FilePath != "" {
			files[source.FilePath]++
		}
	}
	return kinds, TopCounts(packages, 12), TopCounts(files, 12)
}

// topPackageGraphStats ranks packages by their combined node and edge counts.
func topPackageGraphStats(nodes []*basetypes.Node, edges []*basetypes.Edge, nodesByID map[string]*basetypes.Node) (map[string]int, map[string]int) {
	nodeCounts := make(map[string]int)
	for _, node := range nodes {
		if node != nil && node.PkgName != "" {
			nodeCounts[node.PkgName]++
		}
	}
	edgeCounts := make(map[string]int)
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if source := nodesByID[edge.From]; source != nil && source.PkgName != "" {
			edgeCounts[source.PkgName]++
		}
	}
	return TopCounts(nodeCounts, 12), TopCounts(edgeCounts, 12)
}

// topNodes returns the twelve most frequent non-empty values and distinct count.
func topNodes(nodes []*basetypes.Node, key func(*basetypes.Node) string) (map[string]int, int) {
	counts := make(map[string]int)
	for _, node := range nodes {
		if node != nil && key(node) != "" {
			counts[key(node)]++
		}
	}
	keys := make([]string, 0, len(counts))
	for value := range counts {
		keys = append(keys, value)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return topCountsFromKeys(counts, keys, 12), len(counts)
}

// TopCounts returns deterministic frequency-ranked display counts with lexical tie handling.
func TopCounts(counts map[string]int, limit int) map[string]int {
	if limit <= 0 {
		return map[string]int{}
	}
	keys := make([]string, 0, len(counts))
	for value := range counts {
		keys = append(keys, value)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	return topCountsFromKeys(counts, keys, limit)
}

func topCountsFromKeys(counts map[string]int, keys []string, limit int) map[string]int {
	result := make(map[string]int)
	for _, value := range keys {
		if len(result) == limit {
			break
		}
		result[value] = counts[value]
	}
	return result
}

// countNodes groups nodes by a derived key.
func countNodes(nodes []*basetypes.Node, key func(*basetypes.Node) string) map[string]int {
	result := make(map[string]int)
	for _, node := range nodes {
		if node != nil {
			result[key(node)]++
		}
	}
	return result
}

// countEdges groups edges by a derived key.
func countEdges(edges []*basetypes.Edge, key func(*basetypes.Edge) string) map[string]int {
	result := make(map[string]int)
	for _, edge := range edges {
		if edge != nil {
			result[key(edge)]++
		}
	}
	return result
}

// optional wraps a non-empty query value.
func optional(value string) []string {
	if value == "" {
		return nil
	}
	return []string{value}
}

// display supplies the canonical unknown label for empty metadata.
func display(value string) string {
	if value == "" {
		return basetypes.OriginUnknown
	}
	return value
}
