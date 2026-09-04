// Package graphstats computes bounded graph quality and health distributions.
package graphstats

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/batchquery"
	"github.com/winezer0/parser/basetypes"
)

const queryLimit = 100000

// Filter selects graph scope and package constraints.
type Filter struct {
	WorkspaceID, RepoPrefix, ProjectID, ScopeID string
	Packages                                    []string
}

// Result contains supplemental graph quality and health metrics.
type Result struct {
	EdgeKinds, EdgeOrigins, EdgeResolutionStates, NodeResolutionStates map[string]int
	TopPackages, TopFiles                                              map[string]int
	PackageCount, SourceNodeCount, SinkNodeCount, IsolatedNodeCount    int
	CrossPackageEdgeCount, ResolvedEdgeCount, CandidateEdgeCount       int
	UnresolvedEdgeCount, VirtualTargetCount, EdgeQualityTotal          int
	Truncated                                                          bool
}

// Query computes supplemental statistics directly from native graph values.
func Query(ctx context.Context, reader graph_store.ContextQueryReader, filter Filter) (Result, error) {
	nodes, err := queryNodes(ctx, reader, filter)
	if err != nil {
		return Result{}, err
	}
	edges, err := batchquery.QueryEdges(ctx, reader, batchquery.EdgeRequest{
		WorkspaceID: filter.WorkspaceID, RepoPrefix: filter.RepoPrefix, ProjectID: filter.ProjectID,
		ScopeID: filter.ScopeID, Packages: filter.Packages, Limit: queryLimit,
	})
	if err != nil {
		return Result{}, err
	}
	result := Result{
		EdgeKinds:            countEdges(edges, func(edge *basetypes.Edge) string { return display(string(edge.Kind)) }),
		EdgeOrigins:          countEdges(edges, func(edge *basetypes.Edge) string { return display(edge.Origin) }),
		EdgeResolutionStates: countEdges(edges, func(edge *basetypes.Edge) string { return display(edgeState(edge)) }),
		NodeResolutionStates: countNodes(nodes, func(node *basetypes.Node) string { return basetypes.ResolutionStateName(node.ResolutionState) }),
	}
	result.ResolvedEdgeCount, result.CandidateEdgeCount, result.UnresolvedEdgeCount, result.VirtualTargetCount, result.EdgeQualityTotal = edgeQuality(edges)
	result.TopPackages, result.PackageCount = topNodes(nodes, func(node *basetypes.Node) string { return node.PkgName })
	result.TopFiles, _ = topNodes(nodes, func(node *basetypes.Node) string { return node.FilePath })
	result.SourceNodeCount, result.SinkNodeCount, result.IsolatedNodeCount, result.CrossPackageEdgeCount = health(nodes, edges)
	result.Truncated = len(nodes) >= queryLimit || len(edges) >= queryLimit
	return result, ctx.Err()
}

// queryNodes executes the native structured node query.
func queryNodes(ctx context.Context, reader graph_store.ContextQueryReader, filter Filter) ([]*basetypes.Node, error) {
	queryReader, ok := reader.(graph_store.ContextNodeQueryReader)
	if !ok {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	return queryReader.QueryNodesContext(ctx, graph_store.NodeQuery{
		Packages: filter.Packages, RepoPrefixes: optional(filter.RepoPrefix), WorkspaceIDs: optional(filter.WorkspaceID),
		ProjectIDs: optional(filter.ProjectID), ScopeIDs: optional(filter.ScopeID), Limit: queryLimit,
	})
}

// edgeQuality counts resolution classes and virtual targets.
func edgeQuality(edges []*basetypes.Edge) (int, int, int, int, int) {
	virtual := make(map[string]struct{})
	resolved, candidate, unresolved, total := 0, 0, 0, 0
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		total++
		switch edgeState(edge) {
		case string(graphquery.StateResolved):
			resolved++
		case string(graphquery.StateCandidate):
			candidate++
		default:
			unresolved++
		}
		if basetypes.IsUnresolvedTarget(edge.To) {
			virtual[edge.To] = struct{}{}
		}
	}
	return resolved, candidate, unresolved, len(virtual), total
}

// edgeState returns the canonical persisted or candidate resolution state.
func edgeState(edge *basetypes.Edge) string {
	if edge == nil {
		return string(graphquery.StateUnresolved)
	}
	if candidateCount(edge) > 0 || len(graphquery.ExplicitCandidateNodeIDsFromEdge(edge)) > 0 || len(graphquery.CandidateEvidenceFromEdge(edge)) > 0 {
		return string(graphquery.StateCandidate)
	}
	return string(graphquery.ResolutionStateOf(edge))
}

// candidateCount reads the normalized candidate count metadata.
func candidateCount(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[basetypes.MetaCandidateCount].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

// health computes graph degree and cross-package metrics.
func health(nodes []*basetypes.Node, edges []*basetypes.Edge) (int, int, int, int) {
	inDegree, outDegree, packages := make(map[string]int), make(map[string]int), make(map[string]string)
	for _, node := range nodes {
		if node != nil {
			packages[node.ID] = node.PkgName
		}
	}
	crossPackage := 0
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		outDegree[edge.From]++
		inDegree[edge.To]++
		from, to := packages[edge.From], packages[edge.To]
		if from != "" && to != "" && from != to {
			crossPackage++
		}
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
	return sources, sinks, isolated, crossPackage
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
	result := make(map[string]int)
	for _, value := range keys {
		if len(result) == 12 {
			break
		}
		result[value] = counts[value]
	}
	return result, len(counts)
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
