package indexer

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/winezer0/codeindex/graph/graph_store"
	"go.uber.org/zap"
)

const (
	// ContextContractVersion changes when parser/indexer identity semantics change.
	ContextContractVersion = 2
	contextContractKey     = "__codeindex_context_contract"
)

// extractorVersions is bumped when a language extractor changes the shape or
// identity semantics of its graph output. The values are deliberately owned
// by the indexer contract rather than inferred from a dependency build.
var extractorVersions = map[string]int{
	"c": 1, "cpp": 1, "csharp": 1, "elixir": 1, "go": 1,
	"java": 1, "javascript": 1, "kotlin": 1, "php": 1, "python": 1,
	"ruby": 1, "rust": 1, "typescript": 1,
}

type contextContractMetadata struct {
	Contract   int            `json:"__codeindex_context_contract"`
	Extractors map[string]int `json:"extractors"`
}

// ContextContractStale reports whether persisted metadata requires a full rebuild.
func ContextContractStale(stored string) bool {
	var versions contextContractMetadata
	if stored == "" || json.Unmarshal([]byte(stored), &versions) != nil {
		return true
	}
	return versions.Contract != ContextContractVersion || !reflect.DeepEqual(versions.Extractors, extractorVersions)
}

func contextContractSnapshot() string {
	data, err := json.Marshal(contextContractMetadata{
		Contract:   ContextContractVersion,
		Extractors: extractorVersions,
	})
	if err != nil {
		return "{}"
	}
	return string(data)
}

// prepareContextContract records that stale repository data needs a full
// replacement. The actual removal is deferred to the scoped shadow-load
// transaction so a parse failure does not destroy the previous graph.
func (idx *Indexer) prepareContextContract(ctx context.Context) (bool, error) {
	idx.contextContractRebuild = false
	reader, ok := idx.graph.(graph_store.RepoIndexStateReader)
	if !ok {
		return false, nil
	}
	scopeID, err := idx.scopeIDForProject(".")
	if err != nil {
		return false, fmt.Errorf("build index contract scope: %w", err)
	}
	state, found, err := reader.GetRepoIndexStateContext(ctx, scopeID)
	if err != nil {
		return false, fmt.Errorf("read repo index state: %w", err)
	}
	nodeCount, err := graph_store.ReadNodeCountStrict(ctx, idx.graph)
	if err != nil {
		return false, fmt.Errorf("read graph node count: %w", err)
	}
	stale := !found && nodeCount > 0
	if found {
		stale = ContextContractStale(state.ExtractorVersions)
	}
	if !stale {
		return false, nil
	}
	idx.contextContractRebuild = true
	idx.logger.Warn("indexer: context contract requires full rebuild", zap.String("repo", idx.repoPrefix), zap.Bool("state_found", found))
	return true, nil
}
