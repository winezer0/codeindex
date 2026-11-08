package engine

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/plan"
)

// TestNativeExecutionPlanEvidence retains one native payload through graph and CODE failure mapping.
func TestNativeExecutionPlanEvidence(t *testing.T) {
	for _, code := range []bool{false, true} {
		for _, cause := range []error{nil, context.Canceled, errors.New("backend failed")} {
			err := &types.RuleExecutionError{Cause: cause}
			if code {
				err.Code = &codegraph.Execution{Prepared: codegraph.Prepared{SnapshotIdentity: "snapshot"}, Incomplete: true}
			} else {
				err.Node = &graphmatch.Execution{Prepared: graphmatch.Prepared{SnapshotIdentity: "snapshot"}}
			}
			failures, status := graphFailures("rule", err)
			want := ExecutionIncomplete
			if errors.Is(cause, context.Canceled) {
				want = ExecutionCancelled
			}
			if len(failures) != 1 || status != want || failures[0].Code != types.RuleExecutionIncompleteCode || failures[0].NativeExecution != err || failures[0].GraphPreparation != nil || failures[0].CodePreparation != nil {
				t.Fatalf("failures=%+v status=%s", failures, status)
			}
			encoded, encodeErr := json.Marshal(failures[0])
			var reopened TargetFailure
			if encodeErr != nil || json.Unmarshal(encoded, &reopened) != nil || reopened.NativeExecution == nil || reopened.NativeExecution.Cause != nil {
				t.Fatalf("encoded=%s error=%v", encoded, encodeErr)
			}
			if code && reopened.NativeExecution.Code.Prepared.SnapshotIdentity != "snapshot" {
				t.Fatal("CODE snapshot lost")
			}
			if !code && reopened.NativeExecution.Node.Prepared.SnapshotIdentity != "snapshot" {
				t.Fatal("NODE snapshot lost")
			}
			if code {
				failures, scanned, status := regexFailures("rule", []plan.PlannedFile{{Path: "main.go"}}, err)
				if len(failures) != 1 || scanned != 1 || status != want {
					t.Fatalf("CODE status=%s scanned=%d failures=%+v", status, scanned, failures)
				}
			}
		}
	}
	textFailure := &codematch.IncompleteScanError{Issues: []codematch.IncompleteIssue{{FilePath: "main.go", Reason: "file_read_failed"}}}
	failures, scanned, status := regexFailures("rule", []plan.PlannedFile{{Path: "main.go"}}, errors.Join(&types.RuleExecutionError{Code: &codegraph.Execution{}}, textFailure))
	if len(failures) != 2 || scanned != 0 || status != ExecutionFailed {
		t.Fatalf("joined failures=%+v scanned=%d status=%s", failures, scanned, status)
	}
}
