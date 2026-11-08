package indexprep

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

const (
	readStatsError   = "indexprep: read sqlite graph statistics: %w"
	emptyGraphError  = "indexprep: sqlite graph contains no nodes"
	verifyEdgesError = "indexprep: verify edge identities: %w"
	verifyScopeError = "indexprep: verify scope integrity: %w"
)

// ValidateAnalysisContract checks a readonly index without creating or migrating the database.
func ValidateAnalysisContract(ctx context.Context, path string) (err error) {
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	store, err := graph_sqlite.OpenReadOnly(path)
	if err != nil {
		return fmt.Errorf(openStoreError, err)
	}
	defer func() { err = joinCloseError(err, store.Close(), closeStoreError) }()
	return validateStore(ctx, store)
}

// validateStore applies the same analysis, relation and scope checks before any incremental write.
func validateStore(ctx context.Context, store *graph_sqlite.Store) error {
	if err := store.ValidateAnalysisContractContext(ctx); err != nil {
		return err
	}
	stats, err := store.StatsContext(ctx)
	if err != nil {
		return fmt.Errorf(readStatsError, err)
	}
	if stats.TotalNodes == 0 {
		return errors.New(emptyGraphError)
	}
	if err := store.VerifyEdgeIdentitiesContext(ctx); err != nil {
		return fmt.Errorf(verifyEdgesError, err)
	}
	if err := store.ValidateScopeIntegrityContext(ctx); err != nil {
		return fmt.Errorf(verifyScopeError, err)
	}
	return nil
}
