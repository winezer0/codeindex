package query

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	"github.com/winezer0/parser/basetypes"
)

// CodeindexStatus 返回当前索引数据库产物的健康状态和能力清单。
//
// 入参：无。
//
// 返回值：
//   - toolscontract.StatusResult：节点、边、文件、语言、仓库和可选能力统计。
//   - error：当前实现不产生运行时错误，保留返回值便于入口适配层统一处理。
func (s *Service) CodeindexStatus(ctx context.Context) (toolscontract.StatusResult, error) {
	stats, err := readStats(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	fileCount, err := countFiles(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	repos, err := readRepoPrefixValues(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	scopes, err := readScopes(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	repoStats, err := scopedGraphStats(ctx, s.store, scopes)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	result := toolscontract.StatusResult{
		State:                statusState(stats),
		QueryContractVersion: toolscontract.QueryContractVersion,
		Ready:                stats.TotalNodes > 0,
		NodeCount:            stats.TotalNodes,
		EdgeCount:            stats.TotalEdges,
		FileCount:            fileCount,
		RepoPrefixes:         repos,
		Scopes:               scopeInfos(scopes),
		ByKind:               stats.ByKind,
		ByLanguage:           stats.ByLanguage,
		Capabilities:         nil,
		GeneratedAt:          time.Now().UTC(),
		RepoStats:            make(map[string]toolscontract.GraphSummary, len(repoStats)),
	}
	result.Capabilities, err = capabilities(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	for scopeID, summary := range repoStats {
		result.RepoStats[scopeID] = summary
	}
	if len(result.RepoStats) == 0 {
		result.RepoStats = nil
	}
	if err := enrichStatusMetadata(ctx, s.store, &result); err != nil {
		result.State = "error"
		result.Ready = false
		return result, err
	}
	result.Preparation = preparationResult(result)
	return result, nil
}

func scopedGraphStats(ctx context.Context, store graph_store.ContextReader, scopes []scope.CodeScope) (map[string]toolscontract.GraphSummary, error) {
	nodes, err := readAllNodes(ctx, store)
	if err != nil {
		return nil, err
	}
	edges, err := readAllEdges(ctx, store)
	if err != nil {
		return nil, err
	}
	result := make(map[string]toolscontract.GraphSummary, len(scopes))
	for _, codeScope := range scopes {
		result[codeScope.ScopeID] = toolscontract.GraphSummary{
			ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepositoryID: codeScope.RepositoryID,
			RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID,
			ByKind: make(map[string]int), ByLanguage: make(map[string]int),
		}
	}
	nodeByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node == nil {
			continue
		}
		nodeByID[node.ID] = node
		key := node.ScopeID
		if key == "" && len(scopes) == 0 {
			key = node.RepoPrefix
		}
		summary := result[key]
		if summary.ByKind == nil {
			summary.ByKind = make(map[string]int)
			summary.ByLanguage = make(map[string]int)
			summary.ScopeID = node.ScopeID
			summary.WorkspaceID = node.WorkspaceID
			summary.RepositoryID = node.RepositoryID
			summary.RepoPrefix = node.RepoPrefix
			summary.ProjectID = node.ProjectID
		}
		summary.TotalNodes++
		summary.ByKind[string(node.Kind)]++
		summary.ByLanguage[node.Language]++
		result[key] = summary
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		from, to := nodeByID[edge.From], nodeByID[edge.To]
		key := ""
		if from != nil {
			key = from.ScopeID
		}
		if key == "" && to != nil {
			key = to.ScopeID
		}
		if key == "" && len(scopes) == 0 {
			if from != nil {
				key = from.RepoPrefix
			} else if to != nil {
				key = to.RepoPrefix
			}
		}
		if _, ok := result[key]; !ok {
			continue
		}
		summary := result[key]
		summary.TotalEdges++
		result[key] = summary
	}
	return result, nil
}

func preparationResult(status toolscontract.StatusResult) toolscontract.PreparationResult {
	result := toolscontract.PreparationResult{State: "ready", Freshness: "unknown", RepoCount: len(status.RepoPrefixes)}
	for language := range status.ByLanguage {
		result.Languages = append(result.Languages, language)
	}
	for capability, available := range status.Capabilities {
		if available {
			result.Capabilities = append(result.Capabilities, capability)
		}
	}
	sort.Strings(result.Languages)
	sort.Strings(result.Capabilities)
	if !status.Ready {
		result.State = "missing"
		result.Freshness = "unknown"
		result.Reasons = []string{"graph_has_no_nodes"}
		return result
	}
	for _, index := range status.RepoIndexes {
		if index.Dirty {
			result.Freshness = "stale"
			result.Reasons = append(result.Reasons, "repository_index_dirty")
		}
	}
	if len(status.RepoIndexes) < len(status.RepoPrefixes) && result.State == "ready" {
		result.State = "partial"
		result.Reasons = append(result.Reasons, "repository_freshness_unavailable")
	}
	if len(status.RepoIndexes) == len(status.RepoPrefixes) && len(status.RepoPrefixes) > 0 && result.Freshness != "stale" {
		result.Freshness = "verified"
	}
	return result
}

func countFiles(ctx context.Context, store graph_store.ContextReader) (int, error) {
	nodes, err := readNodesByKind(ctx, store, basetypes.KindFile)
	return len(nodes), err
}

func statusState(stats graph_store.GraphStats) string {
	if stats.TotalNodes == 0 {
		return "missing"
	}
	return "ready"
}

func enrichStatusMetadata(ctx context.Context, store graph_store.ContextReader, result *toolscontract.StatusResult) error {
	if reporter, ok := store.(graph_store.DBStatReporter); ok {
		dbBytes, walBytes := reporter.DBStats()
		result.DBBytes = dbBytes
		result.WALBytes = walBytes
	}
	reader, ok := store.(graph_store.RepoIndexStateReader)
	if !ok {
		return nil
	}
	registry, ok := store.(graph_store.ScopeRegistry)
	if !ok {
		return nil
	}
	scopes, err := registry.ListScopesContext(ctx, scope.ScopeFilter{ProjectID: "."})
	if err != nil {
		return wrapBackendError("status_scopes", err)
	}
	indexes, err := repoIndexes(ctx, reader, scopes)
	if err != nil {
		return wrapBackendError("status_metadata", err)
	}
	result.RepoIndexes = indexes
	return nil
}

func repoIndexes(
	ctx context.Context,
	reader graph_store.RepoIndexStateReader,
	scopes []scope.CodeScope,
) (map[string]toolscontract.RepoIndex, error) {
	if len(scopes) == 0 {
		return nil, nil
	}
	out := make(map[string]toolscontract.RepoIndex, len(scopes))
	for _, codeScope := range scopes {
		state, ok, err := reader.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
		if err != nil {
			return nil, wrapBackendError("read repo index state", fmt.Errorf("read repo index state %q: %w", codeScope.ScopeID, err))
		}
		if ok {
			out[codeScope.ScopeID] = repoIndex(state)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func repoIndex(state graph_store.RepoIndexState) toolscontract.RepoIndex {
	return toolscontract.RepoIndex{
		ScopeID:           state.ScopeID,
		WorkspaceID:       state.WorkspaceID,
		RepositoryID:      state.RepositoryID,
		RepoPrefix:        state.RepoPrefix,
		ProjectID:         state.ProjectID,
		IndexedSHA:        state.IndexedSHA,
		Dirty:             state.Dirty,
		IndexedAt:         state.IndexedAt,
		WorkspaceFP:       state.WorkspaceFP,
		NodeCount:         state.NodeCount,
		EdgeCount:         state.EdgeCount,
		ExtractorVersions: state.ExtractorVersions,
	}
}

func readScopes(ctx context.Context, store graph_store.ContextReader) ([]scope.CodeScope, error) {
	registry, ok := store.(graph_store.ScopeRegistry)
	if !ok {
		return nil, nil
	}
	return registry.ListScopesContext(ctx, scope.ScopeFilter{})
}

func scopeInfos(values []scope.CodeScope) []toolscontract.ScopeInfo {
	if len(values) == 0 {
		return nil
	}
	out := make([]toolscontract.ScopeInfo, 0, len(values))
	for _, value := range values {
		out = append(out, toolscontract.ScopeInfo{ScopeID: value.ScopeID, WorkspaceID: value.WorkspaceID, RepositoryID: value.RepositoryID, RepoPrefix: value.RepoPrefix, ProjectID: value.ProjectID})
	}
	return out
}

func capabilities(ctx context.Context, store graph_store.ContextReader) (map[string]bool, error) {
	symbolSearcher := false
	if capability, ok := store.(graph_store.ContextSearchIndexCapability); ok {
		var err error
		symbolSearcher, err = capability.SearchIndexAvailableContext(ctx)
		if err != nil {
			return nil, wrapBackendError("search_index_available", err)
		}
	}
	_, bundleSearcher := store.(graph_store.ContextSymbolBundleSearcher)
	_, hasDeadCode := store.(graph_store.ContextDeadCodeCandidator)
	_, hasFileSubgraph := store.(graph_store.ContextFileSubGraphReader)
	_, hasNodeFan := store.(graph_store.ContextNodeFanAggregator)
	return map[string]bool{
		toolscontract.CapabilitySymbolSearch:       symbolSearcher,
		toolscontract.CapabilitySymbolBundleSearch: bundleSearcher,
		toolscontract.CapabilityDeadCodeCandidates: hasDeadCode,
		toolscontract.CapabilityFileSubgraph:       hasFileSubgraph,
		toolscontract.CapabilityNodeFanCounts:      hasNodeFan,
		toolscontract.CapabilityDataflowEngine:     true,
	}, nil
}
