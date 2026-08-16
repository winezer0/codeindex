package indexer

import (
	"encoding/json"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"go.uber.org/zap"
)

const (
	// ContextContractVersion changes when parser/indexer identity semantics change.
	ContextContractVersion = 2
	contextContractKey     = "__codeindex_context_contract"
)

// ContextContractStale reports whether persisted metadata requires a full rebuild.
func ContextContractStale(stored string) bool {
	var versions map[string]int
	if stored == "" || json.Unmarshal([]byte(stored), &versions) != nil {
		return true
	}
	return versions[contextContractKey] != ContextContractVersion
}

func contextContractSnapshot() string {
	data, err := json.Marshal(map[string]int{contextContractKey: ContextContractVersion})
	if err != nil {
		return "{}"
	}
	return string(data)
}

// prepareContextContract evicts stale repository data before a full rebuild.
func (idx *Indexer) prepareContextContract() (bool, error) {
	reader, ok := idx.graph.(graph_store.RepoIndexStateReader)
	if !ok {
		return false, nil
	}
	state, found, err := reader.GetRepoIndexState(idx.repoPrefix)
	if err != nil {
		return false, fmt.Errorf("read repo index state: %w", err)
	}
	stale := !found && idx.graph.NodeCount() > 0
	if found {
		stale = ContextContractStale(state.ExtractorVersions)
	}
	if !stale {
		return false, nil
	}
	idx.logger.Warn("indexer: context contract requires full rebuild", zap.String("repo", idx.repoPrefix), zap.Bool("state_found", found))
	if nodes, edges := idx.graph.EvictRepo(idx.repoPrefix); nodes > 0 || edges > 0 {
		idx.logger.Info("indexer: evicted stale context-contract graph", zap.String("repo", idx.repoPrefix), zap.Int("nodes", nodes), zap.Int("edges", edges))
	}
	return true, nil
}
