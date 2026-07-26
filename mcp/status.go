package mcp

import (
	"fmt"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CodeindexStatus 返回当前索引数据库产物的健康状态和能力清单。
//
// 入参：无。
//
// 返回值：
//   - StatusResult：节点、边、文件、语言、仓库和可选能力统计。
//   - error：当前实现不产生运行时错误，保留返回值便于 MCP handler 统一处理。
func (s *Service) CodeindexStatus() (StatusResult, error) {
	stats := s.store.Stats()
	repoStats := s.store.RepoStats()
	result := StatusResult{
		State:                statusState(stats),
		QueryContractVersion: QueryContractVersion,
		Ready:                stats.TotalNodes > 0,
		NodeCount:            stats.TotalNodes,
		EdgeCount:            stats.TotalEdges,
		FileCount:            countFiles(s.store),
		RepoPrefixes:         s.store.RepoPrefixes(),
		ByKind:               stats.ByKind,
		ByLanguage:           stats.ByLanguage,
		Capabilities:         capabilities(s.store),
		GeneratedAt:          time.Now().UTC(),
		RepoStats:            make(map[string]GraphSummary, len(repoStats)),
	}
	for repo, stat := range repoStats {
		result.RepoStats[repo] = graphSummary(stat)
	}
	if len(result.RepoStats) == 0 {
		result.RepoStats = nil
	}
	if err := enrichStatusMetadata(s.store, &result); err != nil {
		result.State = "error"
		result.Ready = false
		return result, err
	}
	return result, nil
}

func countFiles(store graph_store.Reader) int {
	count := 0
	for range store.NodesByKind(basetypes.KindFile) {
		count++
	}
	return count
}

func statusState(stats graph_store.GraphStats) string {
	if stats.TotalNodes == 0 {
		return "missing"
	}
	return "ready"
}

func enrichStatusMetadata(store graph_store.Reader, result *StatusResult) error {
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
) (map[string]RepoIndex, error) {
	if len(repos) == 0 {
		return nil, nil
	}
	out := make(map[string]RepoIndex, len(repos))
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

func repoIndex(state graph_store.RepoIndexState) RepoIndex {
	return RepoIndex{
		IndexedSHA:        state.IndexedSHA,
		Dirty:             state.Dirty,
		IndexedAt:         state.IndexedAt,
		WorkspaceFP:       state.WorkspaceFP,
		NodeCount:         state.NodeCount,
		EdgeCount:         state.EdgeCount,
		ExtractorVersions: state.ExtractorVersions,
	}
}

func capabilities(store graph_store.Reader) map[string]bool {
	_, symbolSearcher := store.(graph_store.SymbolSearcher)
	_, bundleSearcher := store.(graph_store.SymbolBundleSearcher)
	_, reachable := store.(graph_store.ReachableForwardByKinds)
	_, edgeKinds := store.(graph_store.EdgesByKindsScanner)
	_, nodeKinds := store.(graph_store.NodesByKindsScanner)
	_, deadCode := store.(graph_store.DeadCodeCandidator)
	_, fileSubgraph := store.(graph_store.FileSubGraphReader)
	_, nodeFan := store.(graph_store.NodeFanAggregator)
	return map[string]bool{
		"symbol_search":         symbolSearcher,
		"symbol_bundle_search":  bundleSearcher,
		"reachable_by_kinds":    reachable,
		"edges_by_kinds":        edgeKinds,
		"nodes_by_kinds":        nodeKinds,
		"dead_code_candidates":  deadCode,
		"file_subgraph":         fileSubgraph,
		"node_fan_counts":       nodeFan,
		"dataflow_query_engine": true,
	}
}
