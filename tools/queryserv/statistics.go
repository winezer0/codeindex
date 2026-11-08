package queryserv

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/graphstats"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/entrypoint"
	"github.com/winezer0/codeindex/tools/queryprojection"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const statisticsEntrypointLimit = 100000
const statisticsTopLimit = 12
const statisticsInvalidBudget = "%w: statistics budgets must be between zero and %d"

// QueryStatistics computes persisted aggregates on the current shared read lease.
func (s *Service) QueryStatistics(ctx context.Context, request toolscontract.StatsQuery) (toolscontract.GraphStats, error) {
	if request.MaxNodes < 0 || request.MaxEdges < 0 || request.MaxNodes > toolscontract.MaxStatisticsWorkLimit || request.MaxEdges > toolscontract.MaxStatisticsWorkLimit {
		return toolscontract.GraphStats{}, fmt.Errorf(statisticsInvalidBudget, toolscontract.ErrInvalidCatalogQuery, toolscontract.MaxStatisticsWorkLimit)
	}
	identity, err := s.querySnapshotIdentity(ctx, request.ExpectedSnapshotIdentity)
	if err != nil {
		return toolscontract.GraphStats{}, err
	}
	structured, ok := s.persistedStore.(graph_store.ContextStructuredQueryReader)
	if !ok {
		return toolscontract.GraphStats{}, toolscontract.ErrCapabilityUnavailable
	}
	reader, ok := s.persistedStore.(graph_store.ContextStatsQueryReader)
	if !ok {
		return toolscontract.GraphStats{}, toolscontract.ErrCapabilityUnavailable
	}
	counts, err := reader.StatsQueryContext(ctx, graph_store.NodeQuery{
		Packages: request.Packages, WorkspaceIDs: optionalFilter(request.WorkspaceID),
		RepoPrefixes: optionalFilter(request.RepoPrefix), ProjectIDs: optionalFilter(request.ProjectID), ScopeIDs: optionalFilter(request.ScopeID),
	})
	if err != nil {
		return toolscontract.GraphStats{}, err
	}
	result := toolscontract.GraphStats{SnapshotIdentity: identity, TotalNodes: counts.TotalNodes, TotalEdges: counts.TotalEdges, FileCount: counts.ByKind[string(basetypes.KindFile)], NodeKinds: maps.Clone(counts.ByKind), Languages: maps.Clone(counts.ByLanguage)}
	result.IndexedAt, err = s.statisticsIndexTime(ctx, request)
	if err != nil {
		return toolscontract.GraphStats{}, err
	}
	quality, err := graphstats.Query(ctx, structured, graphstats.Filter{
		WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID, ScopeID: request.ScopeID,
		Packages: request.Packages, Budget: querypolicy.Budget{MaxNodes: request.MaxNodes, MaxEdges: request.MaxEdges},
	})
	if err != nil {
		return toolscontract.GraphStats{}, err
	}
	applyStatisticsQuality(&result, quality)
	// This projection borrows the existing reader and parser lifetime; it owns no backend or Session.
	persisted := &Service{store: s.persistedStore, entrypointResolver: entrypoint.NewResolver(s.persistedStore)}
	if err := persisted.statisticsEntrypoints(ctx, request, &result); err != nil {
		return toolscontract.GraphStats{}, err
	}
	result.SetNodeKindMetadata()
	return result, ctx.Err()
}

// applyStatisticsQuality projects the canonical native aggregate without changing its exactness.
func applyStatisticsQuality(stats *toolscontract.GraphStats, result graphstats.Result) {
	stats.EdgeKinds, stats.EdgeOrigins = result.EdgeKinds, result.EdgeOrigins
	stats.EdgeResolutionStates, stats.NodeResolutionStates = result.EdgeResolutionStates, result.NodeResolutionStates
	stats.EdgeResolutionSources = result.EdgeResolutionSources
	stats.TopPackages, stats.TopFiles, stats.PackageCount = result.TopPackages, result.TopFiles, result.PackageCount
	stats.TopPackageEdges = result.TopPackageEdges
	stats.UnresolvedEdgeKinds = result.UnresolvedEdgeKinds
	stats.TopUnresolvedPackages, stats.TopUnresolvedFiles = result.TopUnresolvedPackages, result.TopUnresolvedFiles
	stats.InternalPackageCount, stats.StdlibCallPackageCount = result.InternalPackageCount, result.StdlibCallPackageCount
	stats.DependencyCallPackageCount, stats.PackageStatsExact = result.DependencyCallPackageCount, result.PackageStatsExact
	stats.SourceNodeCount, stats.SinkNodeCount = result.SourceNodeCount, result.SinkNodeCount
	stats.IsolatedNodeCount = result.IsolatedNodeCount
	stats.ResolvedEdgeCount, stats.UnresolvedEdgeCount = result.ResolvedEdgeCount, result.UnresolvedEdgeCount
	stats.CandidateEvidenceEdgeCount, stats.UNRSTargetNodeCount = result.CandidateEvidenceEdgeCount, result.VirtualTargetCount
	stats.ResolvedCandidateEvidenceCount = result.ResolvedCandidateEvidenceCount
	stats.SelectionCandidateResidueCount = result.SelectionCandidateResidueCount
	stats.AuditCandidateEvidenceCount = result.AuditCandidateEvidenceCount
	stats.SpeculativeResolvedEdgeCount = result.SpeculativeResolvedEdgeCount
	stats.EdgeQualityExact = result.EdgeQualityExact
	stats.CallEdgeTotal, stats.ResolvedCallEdgeCount = result.CallEdgeTotal, result.ResolvedCallEdgeCount
	stats.UnresolvedCallEdgeCount = result.UnresolvedCallEdgeCount
	stats.ExactCatalogResolvedEdgeCount = result.ExactCatalogResolvedCount
	stats.CallableFallbackResolvedEdgeCount = result.CallableFallbackResolvedCount
	stats.SupplementTruncation = queryprojection.TruncationFromNative(result.Truncation)
	if result.EdgeQualityExact {
		stats.TotalEdges = result.EdgeQualityTotal
	}
}

// statisticsEntrypoints reuses the public entrypoint analysis on persisted graph facts.
func (s *Service) statisticsEntrypoints(ctx context.Context, request toolscontract.StatsQuery, stats *toolscontract.GraphStats) error {
	packages := slices.Compact(slices.Sorted(slices.Values(request.Packages)))
	if len(packages) == 0 || slices.Contains(packages, "") {
		packages = []string{""}
	}
	stats.EntrypointCountExact = true
	remaining := request.MaxNodes
	if remaining == 0 {
		remaining = statisticsEntrypointLimit
	}
	byPackage, byFile := make(map[string]int), make(map[string]int)
	for _, name := range packages {
		if remaining <= 0 {
			stats.EntrypointCountExact = false
			break
		}
		result, err := s.FindEntrypoints(ctx, toolscontract.FindEntrypointsRequest{
			WorkspaceID: request.WorkspaceID, RepoPrefix: request.RepoPrefix, ProjectID: request.ProjectID, ScopeID: request.ScopeID,
			Package: name, IncludeModules: true, Limit: remaining, ScanBudget: remaining,
		})
		if err != nil {
			return err
		}
		stats.EntrypointCount += result.Total
		stats.EntrypointCountExact = stats.EntrypointCountExact && result.TotalExact
		remaining -= result.ScannedNodes
		for _, finding := range result.Findings {
			if finding.Node.Package != "" {
				byPackage[finding.Node.Package]++
			}
			if finding.Node.FilePath != "" {
				byFile[finding.Node.FilePath]++
			}
		}
	}
	stats.TopEntrypointPackages, stats.TopEntrypointFiles = graphstats.TopCounts(byPackage, statisticsTopLimit), graphstats.TopCounts(byFile, statisticsTopLimit)
	return nil
}

// statisticsIndexTime reports the latest matching persisted scope index time.
func (s *Service) statisticsIndexTime(ctx context.Context, request toolscontract.StatsQuery) (*time.Time, error) {
	registry, ok := s.persistedStore.(graph_store.ContextProjectScopeReader)
	if !ok {
		return nil, nil
	}
	reader, ok := s.persistedStore.(graph_store.RepoIndexStateReader)
	if !ok {
		return nil, nil
	}
	scopes, err := registry.ListProjectScopesContext(ctx)
	if err != nil {
		return nil, err
	}
	var latest int64
	for _, item := range scopes {
		if !statisticsScopeMatches(item, request) {
			continue
		}
		state, found, err := reader.GetRepoIndexStateContext(ctx, item.ScopeID)
		if err != nil {
			return nil, err
		}
		if found && state.IndexedAt > latest {
			latest = state.IndexedAt
		}
	}
	if latest == 0 {
		return nil, nil
	}
	result := time.Unix(latest, 0).UTC()
	return &result, nil
}

// statisticsScopeMatches prevents index times from leaking across selected project boundaries.
func statisticsScopeMatches(item graph_store.ProjectScope, request toolscontract.StatsQuery) bool {
	return (request.WorkspaceID == "" || request.WorkspaceID == item.WorkspaceID) &&
		(request.RepoPrefix == "" || request.RepoPrefix == item.RepoPrefix) &&
		(request.ProjectID == "" || request.ProjectID == item.ProjectID) &&
		(request.ScopeID == "" || request.ScopeID == item.ScopeID)
}
