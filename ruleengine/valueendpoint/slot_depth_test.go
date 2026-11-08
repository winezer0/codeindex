package valueendpoint

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestSlotDepthBoundary admits complete incident slots while preserving every real loss diagnostic.
func TestSlotDepthBoundary(t *testing.T) {
	for _, test := range []struct {
		name       string
		truncation toolscontract.QueryTruncation
		allowed    bool
	}{
		{"only_deeper_nodes", toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonMaxDepth}, Depth: 1}, true},
		{"work_lost", toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonMaxDepth, toolscontract.TruncationReasonScanBudget}, Depth: 1}, false},
		{"unknown_depth", toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonMaxDepth}}, false},
		{"unknown_reason", toolscontract.QueryTruncation{Truncated: true, Reasons: []string{"future_reason"}, Depth: 1}, false},
		{"no_reason", toolscontract.QueryTruncation{Truncated: true, Depth: 1}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			partial := toolscontract.GraphContextResult{SnapshotIdentity: "snapshot", Truncation: test.truncation, Edges: []toolscontract.EdgeInfo{
				{From: "root", To: "value", Kind: basetypes.EdgeReturnsTo, HasReturnPosition: true, ReturnPosition: 0},
			}}
			source := contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				return partial, nil
			})
			slots, err := DiscoverReturnIndexes(t.Context(), source, "root")
			if test.allowed {
				if err != nil || !reflect.DeepEqual(slots, []int{0}) {
					t.Fatalf("incident slots=%v error=%v", slots, err)
				}
			} else {
				var incomplete *IncompleteContextError
				if slots != nil || !errors.As(err, &incomplete) || !reflect.DeepEqual(incomplete.Result, partial) {
					t.Fatalf("lost partial context: slots=%v error=%v", slots, err)
				}
			}
			_, _, discoveryErr := DiscoverSources(t.Context(), source, []*toolscontract.NodeInfo{{ID: "root", Kind: basetypes.KindFunction}}, func(*toolscontract.NodeInfo) bool { return true }, DiscoveryOptions{Depth: 1})
			var incomplete *IncompleteContextError
			if !errors.As(discoveryErr, &incomplete) {
				t.Fatalf("deeper discovery lost boundary: %v", discoveryErr)
			}
		})
	}
	if completeIncidentSlots(errors.New("backend failure")) || completeIncidentSlots(errors.Join(&IncompleteContextError{Result: toolscontract.GraphContextResult{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonMaxDepth}, Depth: 1}}}, context.Canceled)) || completeIncidentSlots(&IncompleteContextError{Cause: context.Canceled, Result: toolscontract.GraphContextResult{Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonMaxDepth}, Depth: 1}}}) {
		t.Fatal(fmt.Errorf("non-depth failure was ignored"))
	}
}
