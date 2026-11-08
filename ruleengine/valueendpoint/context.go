package valueendpoint

import (
	"context"
	"errors"
	"fmt"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	contextRequired          = "value endpoint: context is required"
	sourceRequired           = "value endpoint: query source is required"
	incompleteContextMessage = "value endpoint: graph context is incomplete"
	incompleteContextFormat  = "%s (reasons=%v, depth=%d)"
)

// Source borrows the existing public graph-context capability from a fixed Session read pass.
type Source interface {
	QueryGraphContext(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error)
}

// IncompleteContextError preserves native evidence when a bounded read cannot establish all slots.
type IncompleteContextError struct {
	Request toolscontract.GraphContextRequest `json:"request"`
	Result  toolscontract.GraphContextResult  `json:"result"`
	Cause   error                             `json:"-"`
}

// Error describes incomplete endpoint preparation without claiming that no binding exists.
func (err *IncompleteContextError) Error() string {
	if err.Cause != nil {
		return err.Cause.Error()
	}
	return fmt.Sprintf(incompleteContextFormat, incompleteContextMessage, err.Result.Truncation.Reasons, err.Result.Truncation.Depth)
}

// Unwrap retains cancellation, capability and backend failure identity.
func (err *IncompleteContextError) Unwrap() error { return err.Cause }

// readContext delegates traversal and rejects an incomplete context as a complete slot set.
func readContext(ctx context.Context, source Source, request toolscontract.GraphContextRequest) (*toolscontract.GraphContextResult, error) {
	if ctx == nil {
		return nil, errors.New(contextRequired)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if source == nil {
		return nil, errors.New(sourceRequired)
	}
	result, err := source.QueryGraphContext(ctx, request)
	if err != nil {
		return &result, &IncompleteContextError{Request: request, Result: result, Cause: err}
	}
	if result.Truncation.Truncated {
		return &result, &IncompleteContextError{Request: request, Result: result}
	}
	return &result, nil
}
