package pathmatch

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/ruleengine/valueendpoint"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type nodeSourceFunc func(context.Context, toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error)

// GetNodes delegates a snapshot-aware test batch.
func (source nodeSourceFunc) GetNodes(ctx context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
	return source(ctx, request)
}

// pairMaterialization supplies one native path and two independent contexts for the same source ID.
func pairMaterialization() PairMaterialization {
	return PairMaterialization{
		Request: PairRequest{Rule: &rule.Rule{Mode: rule.ModeCF}, Sources: []Endpoint{
			{Endpoint: valueendpoint.Endpoint{ID: "source", RootID: "external", Prefix: []*toolscontract.EdgeInfo{nil, {From: "external", To: "source", Origin: basetypes.OriginASTResolved}}}},
			{Endpoint: valueendpoint.Endpoint{ID: "source"}},
		}, Sinks: []Endpoint{{Endpoint: valueendpoint.Endpoint{ID: "sink"}}}},
		Result: PairResult{FlowPathResult: toolscontract.FlowPathResult{FlowEvidence: toolscontract.FlowEvidence{
			SnapshotIdentity: "snapshot", Nodes: []toolscontract.NodeInfo{{ID: "external"}, {ID: "source", Name: "Input", Meta: map[string]any{"value": "original"}}, {ID: "sink", Name: "Exec"}},
			Paths: []toolscontract.GraphPath{{ID: "path", NodeIDs: []string{"source", "sink"}, Edges: []toolscontract.EdgeInfo{{From: "source", To: "sink", Origin: basetypes.OriginASTResolved, Meta: map[string]any{"value": "original"}}}, Classification: toolscontract.FlowPathCandidate}},
			Gaps:  []toolscontract.Gap{{ID: "pair-gap", Code: "missing"}, {ID: "other-gap", Code: "unrelated"}},
		}, Pairs: []toolscontract.FlowPairResult{{SourceID: "source", TargetID: "sink", State: toolscontract.FlowPairFound, PathIDs: []string{"path"}, GapIDs: []string{"pair-gap"}}}}},
	}
}

// TestMaterializePair preserves contextual fanout, scoped gaps and fully detached evidence.
func TestMaterializePair(t *testing.T) {
	input := pairMaterialization()
	result, err := MaterializePair(t.Context(), nil, input)
	if err != nil || result.Incomplete || len(result.Items) != 2 {
		t.Fatalf("candidates=%+v error=%v", result, err)
	}
	first, second := result.Items[0], result.Items[1]
	if first.SourceIndex != 0 || second.SourceIndex != 1 || first.SinkIndex != 0 || first.RootID != "external" || !reflect.DeepEqual(first.Path.NodeIDs, []string{"external", "source", "sink"}) || !reflect.DeepEqual(first.Gaps, []toolscontract.Gap{{ID: "pair-gap", Code: "missing"}}) || first.Annotation.EdgeCount != 2 {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	first.Nodes["source"].Meta["value"] = "changed"
	first.Path.Edges[1].Meta["value"] = "changed"
	first.Gaps[0].Code = "changed"
	if second.Nodes["source"].Meta["value"] != "original" || second.Path.Edges[0].Meta["value"] != "original" || second.Gaps[0].Code != "missing" || input.Result.Nodes[1].Meta["value"] != "original" {
		t.Fatal("candidate evidence aliases a sibling or native result")
	}
}

// TestMaterializePairPolicy keeps policy filtering separate from native query completeness.
func TestMaterializePairPolicy(t *testing.T) {
	for _, name := range []string{"sanitized", "gadget", "execution_only", "foreign_endpoint", "slots", "unknown_slots", "incomplete", "edge_bounds"} {
		t.Run(name, func(t *testing.T) {
			input := pairMaterialization()
			want := 2
			switch name {
			case "sanitized":
				input.Request.Rule.Sanitizers = []string{"Input"}
				want = 0
			case "gadget":
				input.Request.Rule.Gadgets = []string{"Exec"}
			case "execution_only":
				input.Request.Rule.Mode = rule.ModeTF
				input.Result.Paths[0].Classification = toolscontract.FlowPathExecutionOnly
				want = 0
			case "foreign_endpoint":
				input.Request.Sources[0].ID, input.Request.Sources[1].ID = "", "other"
				want = 0
			case "slots":
				input.Request.Sources[0].ReturnIndexes = []int{1}
				input.Result.Paths[0].Edges[0].Kind = basetypes.EdgeReturnsTo
				input.Result.Paths[0].Edges[0].HasReturnPosition = true
				want = 1
			case "unknown_slots":
				input.Request.Sinks[0].ArgumentIndexes = []int{1}
			case "incomplete":
				input.Result.EndpointsIncomplete = true
			case "edge_bounds":
				input.Result.Paths[0].NodeIDs = nil
			}
			result, err := MaterializePair(t.Context(), nil, input)
			if err != nil || len(result.Items) != want || result.Incomplete != (name == "incomplete") {
				t.Fatalf("candidates=%+v error=%v", result, err)
			}
			if name == "gadget" && !reflect.DeepEqual(result.Items[0].Annotation.Gadgets, []string{"Exec"}) {
				t.Fatalf("gadgets=%v", result.Items[0].Annotation.Gadgets)
			}
		})
	}
}

// TestMaterializeNodeBatch covers same-snapshot partial reads and forbids cross-snapshot evidence.
func TestMaterializeNodeBatch(t *testing.T) {
	failure := errors.New("backend unavailable")
	for _, name := range []string{"complete", "missing", "failure", "foreign", "no_source", "known_endpoints"} {
		t.Run(name, func(t *testing.T) {
			input := pairMaterialization()
			input.Result.Nodes = input.Result.Nodes[:1]
			var source NodeSource = nodeSourceFunc(func(_ context.Context, request toolscontract.NodeBatchRequest) (toolscontract.NodeBatchResult, error) {
				if !reflect.DeepEqual(request, toolscontract.NodeBatchRequest{IDs: []string{"source", "sink"}, ExpectedSnapshotIdentity: "snapshot"}) {
					t.Fatalf("batch=%+v", request)
				}
				read := toolscontract.NodeBatchResult{SnapshotIdentity: "snapshot", Nodes: []toolscontract.NodeInfo{{ID: "source"}, {ID: "sink"}, {ID: "unrequested"}}}
				switch name {
				case "missing":
					read.Nodes = read.Nodes[:1]
				case "failure":
					return read, failure
				case "foreign":
					read.SnapshotIdentity = "other"
				}
				return read, nil
			})
			if name == "no_source" {
				source = nil
			}
			if name == "known_endpoints" {
				source = nil
				input.Request.Sources[0].Node = &toolscontract.NodeInfo{ID: "source"}
				input.Request.Sinks[0].Owner = &toolscontract.NodeInfo{ID: "sink"}
			}
			result, err := MaterializePair(t.Context(), source, input)
			failed := name != "complete" && name != "known_endpoints"
			if (err != nil) != failed || result.Incomplete != failed {
				t.Fatalf("candidates=%+v error=%v", result, err)
			}
			if name == "foreign" && (len(result.Items) != 0 || !errors.Is(err, toolscontract.ErrRevisionMismatch)) {
				t.Fatalf("foreign evidence admitted: %+v %v", result, err)
			}
			if name == "failure" && !errors.Is(err, failure) {
				t.Fatalf("lost backend failure: %v", err)
			}
			if name == "missing" && !reflect.DeepEqual(result.MissingNodeIDs, []string{"sink"}) {
				t.Fatalf("missing=%v", result.MissingNodeIDs)
			}
		})
	}
}

// TestMaterializeNeighborhood preserves natural direction, root fallback and per-root gaps.
func TestMaterializeNeighborhood(t *testing.T) {
	for _, sourceSide := range []bool{true, false} {
		for _, withPath := range []bool{true, false} {
			t.Run(string(rune('A'+boolIndex(sourceSide)*2+boolIndex(withPath))), func(t *testing.T) {
				pair := pairMaterialization()
				endpoint := pair.Request.Sinks[0]
				if sourceSide {
					endpoint = pair.Request.Sources[0]
				}
				input := NeighborhoodMaterialization{Request: NeighborhoodRequest{Rule: pair.Request.Rule, Endpoints: []Endpoint{{}, endpoint}, SourceSide: sourceSide}, Result: NeighborhoodResult{FlowNeighborhoodResult: toolscontract.FlowNeighborhoodResult{FlowEvidence: pair.Result.FlowEvidence, Roots: []toolscontract.FlowRootResult{{RootID: endpoint.ID, State: toolscontract.FlowRootFound, GapIDs: []string{"pair-gap"}}}}}}
				if !withPath {
					input.Result.Paths = nil
				}
				result, err := MaterializeNeighborhood(t.Context(), nil, input)
				if err != nil || len(result.Items) != 1 || len(result.Items[0].Gaps) != 1 {
					t.Fatalf("candidates=%+v error=%v", result, err)
				}
				candidate := result.Items[0]
				if sourceSide && (candidate.SourceIndex != 1 || candidate.SinkIndex != -1) || !sourceSide && (candidate.SinkIndex != 1 || candidate.SourceIndex != -1) {
					t.Fatalf("context indexes=%d/%d", candidate.SourceIndex, candidate.SinkIndex)
				}
				if !withPath && (len(candidate.Path.Edges) != 0 || !reflect.DeepEqual(candidate.Path.NodeIDs, []string{endpoint.ID})) {
					t.Fatalf("root path=%+v", candidate.Path)
				}
			})
		}
	}
}

// boolIndex gives compact deterministic table names.
func boolIndex(value bool) int {
	if value {
		return 1
	}
	return 0
}

// TestMaterializationValidation rejects absent rules, contexts and mismatched graph identities.
func TestMaterializationValidation(t *testing.T) {
	for _, name := range []string{"rule", "context", "canceled", "snapshot", "expected_snapshot"} {
		t.Run(name, func(t *testing.T) {
			input := pairMaterialization()
			ctx := t.Context()
			switch name {
			case "rule":
				input.Request.Rule = nil
			case "context":
				ctx = nil
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "snapshot":
				input.Result.SnapshotIdentity = ""
			case "expected_snapshot":
				input.Request.Options.ExpectedSnapshotIdentity = "other"
			}
			result, err := MaterializePair(ctx, nil, input)
			if err == nil || len(result.Items) != 0 {
				t.Fatalf("candidates=%+v error=%v", result, err)
			}
			one := NeighborhoodMaterialization{Request: NeighborhoodRequest{Rule: input.Request.Rule, Options: input.Request.Options}, Result: NeighborhoodResult{FlowNeighborhoodResult: toolscontract.FlowNeighborhoodResult{FlowEvidence: input.Result.FlowEvidence}}}
			if result, err := MaterializeNeighborhood(ctx, nil, one); err == nil || len(result.Items) != 0 {
				t.Fatalf("neighborhood=%+v error=%v", result, err)
			}
		})
	}
}

// TestMaterializationWorkStates keeps unevaluated and missing query outcomes explicitly incomplete.
func TestMaterializationWorkStates(t *testing.T) {
	for _, state := range []toolscontract.FlowPairState{toolscontract.FlowPairFound, toolscontract.FlowPairNoPath, toolscontract.FlowPairNotEvaluated, toolscontract.FlowPairIncomplete, toolscontract.FlowPairSourceMissing, toolscontract.FlowPairTargetMissing, toolscontract.FlowPairFailed, ""} {
		t.Run(string(state), func(t *testing.T) {
			input := pairMaterialization()
			input.Result.Pairs[0].State = state
			result, err := MaterializePair(t.Context(), nil, input)
			want := state != toolscontract.FlowPairFound && state != toolscontract.FlowPairNoPath
			if err != nil || result.Incomplete != want || len(result.Items) != 2 {
				t.Fatalf("state=%s incomplete=%v error=%v", state, result.Incomplete, err)
			}
		})
	}
	for _, state := range []toolscontract.FlowRootState{toolscontract.FlowRootFound, toolscontract.FlowRootNoPath, toolscontract.FlowRootNotEvaluated, toolscontract.FlowRootIncomplete, toolscontract.FlowRootMissing, ""} {
		input := pairMaterialization()
		one := NeighborhoodMaterialization{Request: NeighborhoodRequest{Rule: input.Request.Rule, Endpoints: input.Request.Sources, SourceSide: true}, Result: NeighborhoodResult{FlowNeighborhoodResult: toolscontract.FlowNeighborhoodResult{FlowEvidence: input.Result.FlowEvidence, Roots: []toolscontract.FlowRootResult{{RootID: "source", State: state}}}}}
		result, err := MaterializeNeighborhood(t.Context(), nil, one)
		want := state != toolscontract.FlowRootFound && state != toolscontract.FlowRootNoPath
		if err != nil || result.Incomplete != want || len(result.Items) != 2 {
			t.Fatalf("root state=%s incomplete=%v error=%v", state, result.Incomplete, err)
		}
	}
}
