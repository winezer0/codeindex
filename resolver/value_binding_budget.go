package resolver

import (
	"errors"

	"github.com/winezer0/parser/basetypes"
)

// ErrValueBindingBudget identifies a bounded resolver value-flow operation that could not finish.
var ErrValueBindingBudget = errors.New(basetypes.GapValueBindingBudget)

// ValueBindingBudgetError describes the local resolver work unit that reached a value-flow bound.
type ValueBindingBudgetError struct {
	Operation  string
	Diagnostic basetypes.StageDiagnostic
	LimitName  string
	Observed   int
	Limit      int
	Recorded   bool
}

// Error preserves the stable value-flow gap code used by existing callers.
func (err *ValueBindingBudgetError) Error() string {
	return basetypes.GapValueBindingBudget
}

// Unwrap allows callers to match the stable budget sentinel while retaining local diagnostic context.
func (err *ValueBindingBudgetError) Unwrap() error {
	return ErrValueBindingBudget
}
