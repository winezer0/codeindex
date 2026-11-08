package engine

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/plan"
)

// TestNativeTextIssueCodes uses structured codes even when the display text is misleading.
func TestNativeTextIssueCodes(t *testing.T) {
	for _, item := range []struct {
		code       string
		wantCode   string
		wantStatus ExecutionStatus
	}{
		{textsearch.IssueSourceChanged, textsearch.IssueSourceChanged, ExecutionFailed},
		{textsearch.IssueReadFailed, fileReadFailedCode, ExecutionFailed},
		{textsearch.IssueMatchLimit, matchLimitReachedCode, ExecutionTruncated},
		{codematch.IssueBudget, codematch.IssueBudget, ExecutionTruncated},
	} {
		t.Run(item.code, func(t *testing.T) {
			failures, scanned, status := regexFailures("rule", []plan.PlannedFile{{Path: "main.go"}}, &codematch.IncompleteScanError{Issues: []codematch.IncompleteIssue{{Code: item.code, FilePath: "main.go", Reason: "source_changed matches exceed limit"}}})
			require.Len(t, failures, 1)
			require.Equal(t, item.wantCode, failures[0].Code)
			require.Equal(t, item.wantStatus, status)
			require.Equal(t, 0, scanned)
		})
	}
}
