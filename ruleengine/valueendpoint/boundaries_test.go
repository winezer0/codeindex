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

type contextSourceFunc func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error)

// QueryGraphContext exposes a controlled public query contract for boundary tests.
func (query contextSourceFunc) QueryGraphContext(ctx context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
	return query(ctx, request)
}

// TestReadContextBoundaries keeps cancellation, missing capability and incomplete evidence distinct.
func TestReadContextBoundaries(t *testing.T) {
	failure := errors.New("read failed")
	partial := toolscontract.GraphContextResult{SnapshotIdentity: "snapshot-a", Nodes: []toolscontract.NodeInfo{{ID: "partial"}},
		Truncation: toolscontract.QueryTruncation{Truncated: true, Reasons: []string{toolscontract.TruncationReasonScanBudget}, ScannedNodes: 7}}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name       string
		ctx        context.Context
		source     Source
		wantError  string
		wantResult *toolscontract.GraphContextResult
	}{
		{name: "nil_context", source: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
			t.Fatal("query reached")
			return toolscontract.GraphContextResult{}, nil
		}), wantError: contextRequired},
		{name: "cancelled", ctx: cancelled, wantError: context.Canceled.Error()},
		{name: "nil_source", ctx: t.Context(), wantError: sourceRequired},
		{name: "failed", ctx: t.Context(), source: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
			return partial, failure
		}), wantError: failure.Error(), wantResult: &partial},
		{name: "incomplete", ctx: t.Context(), source: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
			return partial, nil
		}), wantError: fmt.Sprintf(incompleteContextFormat, incompleteContextMessage, partial.Truncation.Reasons, partial.Truncation.Depth), wantResult: &partial},
		{name: "complete", ctx: t.Context(), source: contextSourceFunc(func(context.Context, toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
			return toolscontract.GraphContextResult{SnapshotIdentity: "snapshot-a"}, nil
		}), wantResult: &toolscontract.GraphContextResult{SnapshotIdentity: "snapshot-a"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := readContext(test.ctx, test.source, toolscontract.GraphContextRequest{})
			message := ""
			if err != nil {
				message = err.Error()
			}
			if message != test.wantError || !reflect.DeepEqual(result, test.wantResult) {
				t.Fatalf("result=%#v error=%q; want=%#v error=%q", result, message, test.wantResult, test.wantError)
			}
			var incomplete *IncompleteContextError
			if test.name == "incomplete" && (!errors.As(err, &incomplete) || !reflect.DeepEqual(incomplete.Result, partial)) {
				t.Fatalf("lost partial context: %v", err)
			}
		})
	}
}

// TestSlotRequestAndBoundary verifies the exact native request and rejects unrelated slot facts.
func TestSlotRequestAndBoundary(t *testing.T) {
	for _, sourceSide := range []bool{true, false} {
		t.Run(fmt.Sprint(sourceSide), func(t *testing.T) {
			direction, kind := toolscontract.GraphContextBackward, basetypes.EdgeArgOf
			if sourceSide {
				direction, kind = toolscontract.GraphContextForward, basetypes.EdgeReturnsTo
			}
			source := contextSourceFunc(func(_ context.Context, request toolscontract.GraphContextRequest) (toolscontract.GraphContextResult, error) {
				expected := toolscontract.GraphContextRequest{RootID: "root", Direction: direction, EdgeKinds: []basetypes.EdgeKind{kind}, Budget: toolscontract.FlowQueryBudget{MaxNodes: 256, MaxEdges: 1024, MaxDepth: 1}}
				if !reflect.DeepEqual(request, expected) {
					t.Fatalf("request=%#v; want=%#v", request, expected)
				}
				return toolscontract.GraphContextResult{Edges: []toolscontract.EdgeInfo{
					{From: "root", To: "root", Kind: kind, HasReturnPosition: true, ReturnPosition: 2, HasArgIndex: true, ArgIndex: 2},
					{From: "root", To: "root", Kind: kind, HasReturnPosition: true, ReturnPosition: 2, HasArgIndex: true, ArgIndex: 2},
					{From: "other", To: "other", Kind: kind, HasReturnPosition: true, ReturnPosition: 3, HasArgIndex: true, ArgIndex: 3},
					{From: "root", To: "root", Kind: basetypes.EdgeCalls, HasReturnPosition: true, ReturnPosition: 4, HasArgIndex: true, ArgIndex: 4},
					{From: "root", To: "root", Kind: kind},
				}}, nil
			})
			var result []int
			var err error
			if sourceSide {
				result, err = DiscoverReturnIndexes(t.Context(), source, "root")
			} else {
				result, err = DiscoverArgumentIndexes(t.Context(), source, "root")
			}
			if err != nil || !reflect.DeepEqual(result, []int{2}) {
				t.Fatalf("slots=%v error=%v; want [2]", result, err)
			}
		})
	}
}

// TestEndpointCloneDetachesSlices prevents caller mutation from changing shared endpoint slots.
func TestEndpointCloneDetachesSlices(t *testing.T) {
	original := Endpoint{RootID: "root", ID: "value", Prefix: []*toolscontract.EdgeInfo{{From: "root", To: "value"}},
		ReturnIndexes: []int{0}, ArgumentIndexes: []int{1}, CarrierNodeIDs: []string{"carrier"}}
	clone := original.Clone()
	clone.Prefix[0] = nil
	clone.ReturnIndexes[0], clone.ArgumentIndexes[0], clone.CarrierNodeIDs[0] = 4, 5, "changed"
	expected := Endpoint{RootID: "root", ID: "value", Prefix: []*toolscontract.EdgeInfo{{From: "root", To: "value"}},
		ReturnIndexes: []int{0}, ArgumentIndexes: []int{1}, CarrierNodeIDs: []string{"carrier"}}
	if !reflect.DeepEqual(original, expected) {
		t.Fatalf("mutated endpoint=%#v", original)
	}
}

// TestEndpointCloneDetachesNodeAndPrefixEvidence prevents candidate mutation from changing sibling contexts.
func TestEndpointCloneDetachesNodeAndPrefixEvidence(t *testing.T) {
	node := &toolscontract.NodeInfo{ID: "source", Meta: map[string]any{"value": "original"}}
	original := Endpoint{Node: node, Owner: node, Prefix: []*toolscontract.EdgeInfo{nil, {From: "source", To: "sink", Meta: map[string]any{"value": "original"}}}}
	clone := original.Clone()
	clone.Node.Meta["value"] = "changed"
	clone.Prefix[1].Meta["value"] = "changed"
	if original.Node.Meta["value"] != "original" || original.Prefix[1].Meta["value"] != "original" || clone.Owner != clone.Node || clone.Node == original.Node {
		t.Fatal("endpoint clone retained mutable evidence aliases")
	}
	other := &toolscontract.NodeInfo{ID: "owner", Meta: map[string]any{"value": "original"}}
	original.Owner = other
	clone = original.Clone()
	clone.Owner.Meta["value"] = "changed"
	if original.Owner.Meta["value"] != "original" || clone.Owner == original.Owner {
		t.Fatal("distinct callable owner retained mutable evidence aliases")
	}
}

// TestNodePatternCompatibility retains the existing public matcher semantics during migration.
func TestNodePatternCompatibility(t *testing.T) {
	node := &toolscontract.NodeInfo{ID: "id", Name: "Query", QualName: "database/sql.DB.Query"}
	for _, test := range []struct {
		pattern string
		node    *toolscontract.NodeInfo
		want    bool
	}{
		{"Query", node, true}, {"DB.Query", node, true}, {"id", node, true}, {"sql.DB.Query", node, true},
		{"Other", node, false}, {"^database/sql.*Query$", node, true}, {"^Other$", node, false},
		{"database/sql.(*DB).Query", node, true}, {"[", node, false}, {"", node, false}, {"Query", nil, false},
	} {
		t.Run(test.pattern, func(t *testing.T) {
			if got := MatchNodePattern(test.node, test.pattern); got != test.want {
				t.Fatalf("pattern=%q result=%v; want %v", test.pattern, got, test.want)
			}
		})
	}
}
