package indexer

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/pipeline"
)

// ContextContractStale reports whether persisted metadata requires a full rebuild.
func ContextContractStale(stored string) bool {
	return analysiscontract.ContractStale(stored)
}
func contextContractSnapshot(stdlibCallableFallbackEnabled bool) string {
	return contextContractSnapshotWithCapabilities(stdlibCallableFallbackEnabled, false)
}

func contextContractSnapshotWithCapabilities(stdlibCallableFallbackEnabled, fullValueFlowEnabled bool) string {
	return analysiscontract.ContractSnapshotWithIndexCapabilities(stdlibCallableFallbackEnabled, fullValueFlowEnabled)
}

func contextContractSnapshotWithDataflowCapabilities(stdlibCallableFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled bool) string {
	return analysiscontract.ContractSnapshotWithDataflowCapabilities(stdlibCallableFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled)
}

func configuredFullValueFlow(options pipeline.ExtractOptions) bool {
	return options.StageEnabled(pipeline.StageFullValueFlow)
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
		stale = analysiscontract.RuntimeDataflowContractStale(
			state.AnalysisContractSnapshot,
			idx.config.EnableStdlibCallableFallback,
			idx.config.ParserOptions.StageEnabled(pipeline.StageBaseValueFlow),
			configuredFullValueFlow(idx.config.ParserOptions),
		)
	}
	if found && !analysiscontract.SystemEnvironmentContractMatches(state.AnalysisContractSnapshot, idx.config.SystemEnvironments) {
		stale = true
	}
	if !stale {
		return false, nil
	}
	idx.contextContractRebuild = true
	idx.logger.Warn("indexer: context contract requires full rebuild", slog.String("repo", idx.repoPrefix), slog.Bool("state_found", found))
	return true, nil
}
