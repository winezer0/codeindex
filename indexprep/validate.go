package indexprep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

const (
	readStatsError         = "indexprep: read sqlite graph statistics: %w"
	emptyGraphError        = "indexprep: sqlite graph contains no nodes"
	verifyEdgesError       = "indexprep: verify edge identities: %w"
	verifyScopeError       = "indexprep: verify scope integrity: %w"
	capabilityStateMissing = "indexprep: index capability state is missing"
	capabilityStateStale   = "indexprep: index capabilities differ from the requested build configuration"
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

// ReadFullValueFlowStatus reads the published build capability from root scopes.
// Mixed scope states are reported as partial so callers never treat an incomplete
// index as an authoritative negative result.
func ReadFullValueFlowStatus(ctx context.Context, path string) (status string, err error) {
	capabilities, err := ReadDataflowCapabilities(ctx, path)
	if err != nil {
		return "", err
	}
	return capabilities.FullValueFlowStatus, nil
}

// ReadDataflowCapabilities reads the published base/full value-flow capabilities from root scopes.
func ReadDataflowCapabilities(ctx context.Context, path string) (capabilities analysiscontract.DataflowCapabilities, err error) {
	if ctx == nil {
		return analysiscontract.DataflowCapabilities{}, graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return analysiscontract.DataflowCapabilities{}, err
	}
	store, err := graph_sqlite.OpenReadOnly(path)
	if err != nil {
		return analysiscontract.DataflowCapabilities{}, fmt.Errorf(openStoreError, err)
	}
	defer func() { err = joinCloseError(err, store.Close(), closeStoreError) }()
	scopes, err := store.ListScopesContext(ctx, scope.ScopeFilter{ProjectID: "."})
	if err != nil {
		return analysiscontract.DataflowCapabilities{}, fmt.Errorf("indexprep: list dataflow capability scopes: %w", err)
	}
	if len(scopes) == 0 {
		return analysiscontract.DataflowCapabilities{}, fmt.Errorf(capabilityStateMissing)
	}
	initialized := false
	for _, codeScope := range scopes {
		state, found, err := store.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
		if err != nil {
			return analysiscontract.DataflowCapabilities{}, fmt.Errorf("indexprep: read dataflow capability state for %q: %w", codeScope.ScopeID, err)
		}
		if !found {
			return analysiscontract.DataflowCapabilities{}, fmt.Errorf("%s: %q", capabilityStateMissing, codeScope.ScopeID)
		}
		var metadata analysiscontract.ContractMetadata
		if err := json.Unmarshal([]byte(state.AnalysisContractSnapshot), &metadata); err != nil {
			return analysiscontract.DataflowCapabilities{}, fmt.Errorf("indexprep: decode dataflow capability state for %q: %w", codeScope.ScopeID, err)
		}
		current := analysiscontract.DataflowCapabilities{FullValueFlowStatus: metadata.FullValueFlowStatus}
		if metadata.FullValueFlowEnabled == nil || current.FullValueFlowStatus != analysiscontract.FullValueFlowStatusDisabled &&
			current.FullValueFlowStatus != analysiscontract.FullValueFlowStatusComplete && current.FullValueFlowStatus != analysiscontract.FullValueFlowStatusPartial {
			return analysiscontract.DataflowCapabilities{}, fmt.Errorf("indexprep: dataflow capability state is unknown for %q", codeScope.ScopeID)
		}
		// Legacy project indexes always used the default parser pipeline, whose base value-flow stage was enabled.
		current.BaseValueFlowEnabled = metadata.BaseValueFlowEnabled == nil || *metadata.BaseValueFlowEnabled
		current.FullValueFlowEnabled = *metadata.FullValueFlowEnabled
		if !initialized {
			capabilities, initialized = current, true
			continue
		}
		if capabilities.BaseValueFlowEnabled != current.BaseValueFlowEnabled || capabilities.FullValueFlowEnabled != current.FullValueFlowEnabled {
			return analysiscontract.DataflowCapabilities{}, fmt.Errorf("indexprep: dataflow capabilities differ across scopes")
		}
		if capabilities.FullValueFlowStatus != current.FullValueFlowStatus {
			capabilities.FullValueFlowStatus = analysiscontract.FullValueFlowStatusPartial
		}
	}
	return capabilities, nil
}

// ValidateAnalysisContractWithCapabilities validates the index and requires every indexed scope to match build-time capabilities.
func ValidateAnalysisContractWithCapabilities(ctx context.Context, path string, stdlibCallableFallbackEnabled, fullValueFlowEnabled bool) (err error) {
	return ValidateAnalysisContractWithDataflowCapabilities(ctx, path, stdlibCallableFallbackEnabled, true, fullValueFlowEnabled)
}

// ValidateAnalysisContractWithDataflowCapabilities validates requested base and full flow build capabilities.
func ValidateAnalysisContractWithDataflowCapabilities(ctx context.Context, path string, stdlibCallableFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled bool) (err error) {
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
	if err := validateStore(ctx, store); err != nil {
		return err
	}
	scopes, err := store.ListScopesContext(ctx, scope.ScopeFilter{ProjectID: "."})
	if err != nil {
		return fmt.Errorf("indexprep: list capability scopes: %w", err)
	}
	if len(scopes) == 0 {
		return fmt.Errorf(capabilityStateMissing)
	}
	for _, codeScope := range scopes {
		state, found, err := store.GetRepoIndexStateContext(ctx, codeScope.ScopeID)
		if err != nil {
			return fmt.Errorf("indexprep: read capability state for %q: %w", codeScope.ScopeID, err)
		}
		if !found {
			return fmt.Errorf("%s: %q", capabilityStateMissing, codeScope.ScopeID)
		}
		if analysiscontract.RuntimeDataflowContractStale(state.AnalysisContractSnapshot,
			stdlibCallableFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled) {
			return fmt.Errorf("%s: %q", capabilityStateStale, codeScope.ScopeID)
		}
	}
	return nil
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
