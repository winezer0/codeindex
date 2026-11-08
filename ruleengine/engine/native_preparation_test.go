package engine

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/plan"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestGraphPreparationFailure retains raw native evidence through the frozen execution report.
func TestGraphPreparationFailure(t *testing.T) {
	for _, cause := range []error{errors.New("native backend failure"), context.Canceled, context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			prepared := graphmatch.Prepared{SnapshotIdentity: "fixed-snapshot", Incomplete: true,
				ContextFailure: &valueendpoint.IncompleteContextError{Request: toolscontract.GraphContextRequest{RootID: "sink"},
					Result: toolscontract.GraphContextResult{SnapshotIdentity: "fixed-snapshot", Nodes: []toolscontract.NodeInfo{{ID: "partial"}}}, Cause: cause}}
			failures, status := graphFailures("native-rule", &graphmatch.PreparationError{Result: prepared, Cause: cause})
			wantStatus := ExecutionIncomplete
			if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
				wantStatus = ExecutionCancelled
			}
			if len(failures) != 1 || status != wantStatus || failures[0].Code != graphmatch.PreparationIncompleteCode || failures[0].RuleID != "native-rule" || failures[0].Message != cause.Error() || !reflect.DeepEqual(failures[0].GraphPreparation, &prepared) {
				t.Fatalf("failures=%#v status=%s", failures, status)
			}
			encoded, err := json.Marshal(failures[0])
			if err != nil {
				t.Fatal(err)
			}
			var reopened TargetFailure
			if err := json.Unmarshal(encoded, &reopened); err != nil || reopened.GraphPreparation == nil || reopened.GraphPreparation.ContextFailure == nil || reopened.GraphPreparation.ContextFailure.Request.RootID != "sink" || reopened.GraphPreparation.ContextFailure.Result.Nodes[0].ID != "partial" {
				t.Fatalf("serialized native evidence=%s error=%v", encoded, err)
			}
		})
	}
}

// TestCodePreparationFailure preserves native CODE evidence and independent text failures in plan outcomes.
func TestCodePreparationFailure(t *testing.T) {
	prepared := codegraph.Prepared{SnapshotIdentity: "snapshot", Incomplete: true, Occurrences: []codegraph.Occurrence{{Processed: true}, {}}}
	for _, cause := range []error{nil, errors.New("backend failure"), context.Canceled} {
		input := &codegraph.PreparationError{Result: prepared, Cause: cause}
		failures, scanned, status := regexFailures("code-rule", []plan.PlannedFile{{Path: "main.go"}}, input)
		wantStatus := ExecutionIncomplete
		if errors.Is(cause, context.Canceled) {
			wantStatus = ExecutionCancelled
		}
		if len(failures) != 1 || scanned != 1 || status != wantStatus || failures[0].Code != codegraph.PreparationIncompleteCode || !reflect.DeepEqual(failures[0].CodePreparation, &prepared) {
			t.Fatalf("failures=%+v scanned=%d status=%s", failures, scanned, status)
		}
	}
	textFailure := &codematch.IncompleteScanError{Issues: []codematch.IncompleteIssue{{FilePath: "main.go", Reason: "file_read_failed"}}}
	failures, scanned, status := regexFailures("code-rule", []plan.PlannedFile{{Path: "main.go"}}, errors.Join(&codegraph.PreparationError{Result: prepared}, textFailure))
	if len(failures) != 2 || scanned != 0 || status != ExecutionFailed {
		t.Fatalf("joined failures=%+v scanned=%d status=%s", failures, scanned, status)
	}
}

// TestJoinedPreparationAndPathFailures retains both kinds of native loss in the structured report.
func TestJoinedPreparationAndPathFailures(t *testing.T) {
	prepared := graphmatch.Prepared{SnapshotIdentity: "snapshot", Incomplete: true}
	query := &types.RuleExecutionError{Node: &graphmatch.Execution{Prepared: graphmatch.Prepared{SnapshotIdentity: "snapshot"}}}
	failures, status := graphFailures("rule", errors.Join(&graphmatch.PreparationError{Result: prepared}, query))
	if status != ExecutionIncomplete || len(failures) != 2 || failures[0].Code != graphmatch.PreparationIncompleteCode || failures[0].GraphPreparation == nil || failures[1].Code != types.RuleExecutionIncompleteCode || failures[1].NativeExecution == nil {
		t.Fatalf("failures=%#v status=%s", failures, status)
	}
}
