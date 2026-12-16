package indexer

import (
	"context"
	"log/slog"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// traceExtractionDiagnostics streams detailed parser evidence through the caller's
// independently configured log sinks without retaining an additional archive.
func traceExtractionDiagnostics(ctx context.Context, logger *slog.Logger, file string, diagnostics []basetypes.StageDiagnostic) {
	if logger == nil || !logger.Enabled(ctx, slog.LevelDebug) {
		return
	}
	for _, diagnostic := range diagnostics {
		logger.DebugContext(ctx, "indexer extraction diagnostic", slog.String("file", file), slog.Any("diagnostic", diagnostic))
	}
}

func compactValueFlowDiagnosticDetails(ctx context.Context, graph graph_store.ContextGraphWriter, repository scope.RepositoryScope, logger *slog.Logger) error {
	if graph == nil {
		return nil
	}
	compactor, ok := graph.(graph_store.ValueFlowDiagnosticDetailCompactor)
	if !ok {
		if logger != nil {
			logger.DebugContext(ctx, "graph backend does not support Value Flow diagnostic compaction; retaining detailed records")
		}
		return nil
	}
	changed, err := compactor.CompactValueFlowDiagnosticDetailsContext(ctx, repository)
	if err != nil {
		return err
	}
	if logger != nil && changed > 0 {
		logger.DebugContext(ctx, "compacted verbose Value Flow diagnostics", slog.Int("nodes", changed), slog.String("workspace_id", repository.WorkspaceID), slog.String("repo_prefix", repository.RepoPrefix))
	}
	return nil
}
