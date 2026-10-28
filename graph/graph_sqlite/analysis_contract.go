package graph_sqlite

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
)

// ValidateAnalysisContractContext rejects missing or stale persisted index
// contracts. A readable graph must always identify the analysis contract that
// produced it; fixture databases must persist an explicit current snapshot as
// well.
func (s *Store) ValidateAnalysisContractContext(ctx context.Context) error {
	if err := contextErr(ctx); err != nil {
		return err
	}
	rows, err := s.readQueryer(ctx).QueryContext(ctx, `
		SELECT scope_id, analysis_contract_snapshot
		FROM code_scopes WHERE indexed_at IS NOT NULL
		ORDER BY scope_id`)
	if err != nil {
		return backendErr("analysis_contract_query", err)
	}
	defer rows.Close()
	var scopes int
	for rows.Next() {
		scopes++
		var scopeID, stored string
		if err := rows.Scan(&scopeID, &stored); err != nil {
			return backendErr("analysis_contract_scan", err)
		}
		if analysiscontract.ContractStale(stored) {
			return fmt.Errorf("sqlite analysis contract for scope %q is stale; rebuild required", scopeID)
		}
	}
	if err := rows.Err(); err != nil {
		return backendErr("analysis_contract_rows", err)
	}
	if scopes == 0 {
		return fmt.Errorf("sqlite analysis contract is missing; rebuild required")
	}
	return nil
}
