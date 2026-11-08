package finding

import (
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	// RuleExecutionIncompleteCode identifies retained native execution evidence.
	RuleExecutionIncompleteCode    = "rule_execution_incomplete"
	ruleExecutionIncompleteMessage = "rule execution: native evidence is incomplete"
)

// RuleExecutionError retains raw execution evidence at application finding-only boundaries.
type RuleExecutionError struct {
	Node      *graphmatch.Execution          `json:"node,omitempty"`
	Code      *codegraph.Execution           `json:"code,omitempty"`
	Discovery *toolscontract.QueryTruncation `json:"discovery,omitempty"`
	Cause     error                          `json:"-"`
}

// Error preserves the underlying diagnostic without claiming a vulnerability verdict.
func (err *RuleExecutionError) Error() string {
	if err.Cause != nil {
		return err.Cause.Error()
	}
	return ruleExecutionIncompleteMessage
}

// Unwrap preserves cancellation, preparation and query error classifications.
func (err *RuleExecutionError) Unwrap() error { return err.Cause }
