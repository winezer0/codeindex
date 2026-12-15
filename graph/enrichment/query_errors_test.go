package enrichment

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestQueryErrorClassification retains independent failures inside joined diagnostics.
func TestQueryErrorClassification(t *testing.T) {
	loss := &CandidateDiscoveryError{Truncation: toolscontract.QueryTruncation{Truncated: true}}
	fatal := errors.New("backend failed")
	for _, item := range []struct {
		name              string
		err               error
		loss, unavailable bool
	}{
		{"nil", nil, false, false},
		{"loss", fmt.Errorf("discovery: %w", loss), true, false},
		{"multiple_loss", errors.Join(loss, loss), true, false},
		{"loss_and_failure", errors.Join(loss, fatal), false, false},
		{"unavailable", fmt.Errorf("capability: %w", toolscontract.ErrCapabilityUnavailable), false, true},
		{"unavailable_and_failure", errors.Join(toolscontract.ErrCapabilityUnavailable, fatal), false, false},
	} {
		t.Run(item.name, func(t *testing.T) {
			require.Equal(t, item.loss, onlyDiscoveryLoss(item.err))
			require.Equal(t, item.unavailable, onlyUnavailable(item.err))
		})
	}
}

// TestQueryRetryJoinedFailures must not publish or retry after an independent discovery failure.
func TestQueryRetryJoinedFailures(t *testing.T) {
	fatal := errors.New("backend failed")
	for _, diagnostic := range []error{&CandidateDiscoveryError{}, toolscontract.ErrCapabilityUnavailable} {
		queries := 0
		err := RunFullValueFlowQuery(t.Context(), QueryCapabilities{BudgetedFullValue: &retryTestProvider{}}, FullValueFlowRetry{
			Budget: FullValueFlowBudget{Enabled: true},
			Query:  func(context.Context) (bool, error) { queries++; return true, nil },
			Discover: func(context.Context, FullValueFlowBudget) ([]FullValueFlowCandidate, error) {
				return nil, errors.Join(diagnostic, fatal)
			},
			OnDiscoveryIncomplete: func(toolscontract.QueryTruncation) {},
		})
		require.ErrorIs(t, err, fatal)
		require.Equal(t, 1, queries)
	}
}
