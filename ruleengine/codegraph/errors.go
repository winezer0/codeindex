package codegraph

import (
	"errors"

	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
)

// PreparationIncompleteCode identifies lost CODE occurrence preparation work.
const PreparationIncompleteCode = "rule_code_preparation_incomplete"

const incompletePreparationMessage = "rule code graph: occurrence preparation is incomplete"

// PreparationError preserves occurrence evidence alongside the original query failure.
type PreparationError struct {
	Result Prepared
	Cause  error
}

// Error preserves the original diagnostic while allowing bounded loss without a backend error.
func (err *PreparationError) Error() string {
	if err.Cause != nil {
		return err.Cause.Error()
	}
	return incompletePreparationMessage
}

// Unwrap preserves cancellation and backend error identities.
func (err *PreparationError) Unwrap() error { return err.Cause }

// retainFailure freezes native context evidence before returning a structured preparation error.
func retainFailure(result *Prepared, err *error) {
	if *err == nil {
		return
	}
	result.Incomplete = true
	var contextFailure *valueendpoint.IncompleteContextError
	if errors.As(*err, &contextFailure) {
		result.ContextFailure = contextFailure
	}
	*err = &PreparationError{Result: *result, Cause: *err}
}
