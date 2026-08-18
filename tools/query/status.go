package query

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// CodeindexStatus 返回当前索引数据库产物的健康状态和能力清单。
//
// 入参：无。
//
// 返回值：
//   - toolscontract.StatusResult：节点、边、文件、语言、仓库和可选能力统计。
//   - error：当前实现不产生运行时错误，保留返回值便于 MCP handler 统一处理。
func (s *Service) CodeindexStatus(ctx context.Context) (toolscontract.StatusResult, error) {
	stats, err := readStats(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	repoStats, err := readRepoStats(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	fileCount, err := countFiles(ctx, s.store)
	if err != nil {
		return toolscontract.StatusResult{}, err
	}
	repos, err := readRepoPrefixes(ctx, s.store)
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
		ByKind:               stats.ByKind,
		ByLanguage:           stats.ByLanguage,
		Capabilities:         capabilities(s.store),
		GeneratedAt:          time.Now().UTC(),
		RepoStats:            make(map[string]toolscontract.GraphSummary, len(repoStats)),
	}
	for repo, stat := range repoStats {
		result.RepoStats[repo] = toolscontract.GraphSummary{
			TotalNodes: stat.TotalNodes,
			TotalEdges: stat.TotalEdges,
			ByKind:     stat.ByKind,
			ByLanguage: stat.ByLanguage,
		}
	}
	if len(result.RepoStats) == 0 {
		result.RepoStats = nil
	}
	if err := enrichStatusMetadata(s.store, &result); err != nil {
		result.State = "error"
		result.Ready = false
		return result, err
	}
	result.Preparation = preparationResult(result)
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

func enrichStatusMetadata(store graph_store.ContextReader, result *toolscontract.StatusResult) error {
	if reporter, ok := store.(graph_store.DBStatReporter); ok {
		dbBytes, walBytes := reporter.DBStats()
		result.DBBytes = dbBytes
		result.WALBytes = walBytes
	}
	reader, ok := store.(graph_store.RepoIndexStateReader)
	if !ok {
		return nil
	}
	indexes, err := repoIndexes(reader, result.RepoPrefixes)
	if err != nil {
		return err
	}
	result.RepoIndexes = indexes
	return nil
}

func repoIndexes(
	reader graph_store.RepoIndexStateReader,
	repos []string,
) (map[string]toolscontract.RepoIndex, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	out := make(map[string]toolscontract.RepoIndex, len(repos))
	for _, repo := range repos {
		state, ok, err := reader.GetRepoIndexState(repo)
		if err != nil {
			return nil, fmt.Errorf("read repo index state %q: %w", repo, err)
		}
		if ok {
			out[repo] = repoIndex(state)
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func repoIndex(state graph_store.RepoIndexState) toolscontract.RepoIndex {
	return toolscontract.RepoIndex{
		IndexedSHA:        state.IndexedSHA,
		Dirty:             state.Dirty,
		IndexedAt:         state.IndexedAt,
		WorkspaceFP:       state.WorkspaceFP,
		NodeCount:         state.NodeCount,
		EdgeCount:         state.EdgeCount,
		ExtractorVersions: state.ExtractorVersions,
	}
}

func capabilities(store graph_store.ContextReader) map[string]bool {
	capability, hasSearchIndex := store.(graph_store.SearchIndexCapability)
	symbolSearcher := hasSearchIndex && capability.SearchIndexAvailable()
	_, bundleSearcher := store.(graph_store.SymbolBundleSearcher)
	_, deadCode := store.(graph_store.DeadCodeCandidator)
	_, fileSubgraph := store.(graph_store.FileSubGraphReader)
	_, nodeFan := store.(graph_store.NodeFanAggregator)
	return map[string]bool{
		"symbol_search":         symbolSearcher,
		"symbol_bundle_search":  bundleSearcher,
		"dead_code_candidates":  deadCode,
		"file_subgraph":         fileSubgraph,
		"node_fan_counts":       nodeFan,
		"dataflow_query_engine": true,
	}
}
