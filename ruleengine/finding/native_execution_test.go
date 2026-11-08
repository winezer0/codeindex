package finding

import (
	"encoding/json"
	"errors"
	"testing"
)

// TestRuleExecutionError preserves classification and excludes implementation errors from JSON evidence.
func TestRuleExecutionError(t *testing.T) {
	failure := errors.New("backend failed")
	for _, item := range []struct {
		cause   error
		message string
	}{{nil, ruleExecutionIncompleteMessage}, {failure, "backend failed"}} {
		err := &RuleExecutionError{Cause: item.cause}
		if err.Error() != item.message || (item.cause != nil && !errors.Is(err, item.cause)) || (item.cause == nil && err.Unwrap() != nil) {
			t.Fatalf("error=%v cause=%v", err, item.cause)
		}
		encoded, marshalErr := json.Marshal(err)
		if marshalErr != nil || string(encoded) != "{}" {
			t.Fatalf("encoded=%s err=%v", encoded, marshalErr)
		}
	}
}
