package flowhttp

import (
	"reflect"
	"testing"

	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestNormalizeFlowPathRetention(t *testing.T) {
	for _, value := range []string{"", flowPathRetentionSemanticDedup, flowPathRetentionHighestConfidence, flowPathRetentionCoveredPathDedup, flowPathRetentionNodeEdgeDedup} {
		if _, err := normalizeFlowPathRetention(value); err != nil {
			t.Fatalf("normalizeFlowPathRetention(%q): %v", value, err)
		}
	}
	for _, value := range []string{"unknown", "all", "best", "conservative", "strict", "exact_chain_dedup", "function_flow_dedup"} {
		if _, err := normalizeFlowPathRetention(value); err == nil {
			t.Fatalf("unsupported HTTP retention policy accepted: %s", value)
		}
	}
}

// TestFlowCoveragePreservesQueryAndRelationBoundaries checks the HTTP projection contract.
func TestFlowCoveragePreservesQueryAndRelationBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		change func(*flowPath)
	}{
		{"root", func(p *flowPath) { p.RootID = "other" }},
		{"direction", func(p *flowPath) { p.Direction = "reverse" }},
		{"classification", func(p *flowPath) { p.Classification = basetypes.ValueProofVerified }},
		{"argument", func(p *flowPath) { p.Edges[0].ArgIndex = 2; p.Edges[0].HasArgIndex = true }},
		{"dynamic key", func(p *flowPath) {
			p.Edges[0] = graphview.PresentRelation(toolscontract.EdgeInfo{From: "b", To: "c", Kind: "calls", DynamicKey: "other"})
		}},
		{"unknown short state", func(p *flowPath) { p.State = "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			long := testFlowRetentionPath([]string{"a", "b", "c"}, []string{"calls", "calls"}, .8)
			short := testFlowRetentionPath([]string{"b", "c"}, []string{"calls"}, .8)
			tt.change(&short)
			got := retainFlowPaths([]flowPath{long, short}, flowPathRetentionCoveredPathDedup)
			if len(got) != 2 {
				t.Fatalf("retained %d paths, want both", len(got))
			}
		})
	}
	long := testFlowRetentionPath([]string{"a", "b", "c", "d"}, []string{"calls", "calls", "calls"}, .8)
	short := testFlowRetentionPath([]string{"b", "c"}, []string{"calls"}, .8)
	branch := testFlowRetentionPath([]string{"a", "c", "d"}, []string{"calls", "calls"}, .8)
	got := retainFlowPaths([]flowPath{short, long, branch}, flowPathRetentionCoveredPathDedup)
	ids := make([][]string, 0, len(got))
	for _, path := range got {
		ids = append(ids, flowPathNodeIDs(path))
	}
	if len(ids) != 2 || !(reflect.DeepEqual(ids[0], []string{"a", "b", "c", "d"}) || reflect.DeepEqual(ids[1], []string{"a", "b", "c", "d"})) {
		t.Fatalf("retained paths = %v", ids)
	}
}

func TestRetainFlowPathsUsesSharedPolicies(t *testing.T) {
	short := testFlowRetentionPath([]string{"a", "b"}, []string{"calls"}, 0.8)
	long := testFlowRetentionPath([]string{"a", "b", "c"}, []string{"calls", "calls"}, 0.8)
	strictVariant := testFlowRetentionPath([]string{"a", "b"}, []string{"route_to_handler"}, 0.9)

	if got := retainFlowPaths([]flowPath{short, long}, flowPathRetentionCoveredPathDedup); len(got) != 1 || len(got[0].Nodes) != 3 {
		t.Fatalf("conservative paths = %+v, want only the longer path", got)
	}
	if got := retainFlowPaths([]flowPath{short, strictVariant}, flowPathRetentionNodeEdgeDedup); len(got) != 2 {
		t.Fatalf("strict paths = %d, want two edge-distinct paths", len(got))
	}
	if got := retainFlowPaths([]flowPath{long, testFlowRetentionPath([]string{"a", "c"}, []string{"calls"}, 0.8)}, flowPathRetentionHighestConfidence); len(got) != 1 || len(got[0].Nodes) != 2 {
		t.Fatalf("best paths = %+v, want the shorter endpoint path", got)
	}
}

func TestFlowPathCandidateBudgetAndDisplayLimit(t *testing.T) {
	if got := flowPathCandidateBudget(20); got != 80 {
		t.Fatalf("candidate budget = %d, want 80", got)
	}
	if got := flowPathCandidateBudget(200); got != flowPathCandidateLimit {
		t.Fatalf("bounded candidate budget = %d, want %d", got, flowPathCandidateLimit)
	}
	paths, truncated := limitFlowPaths([]flowPath{{}, {}, {}}, 2)
	if len(paths) != 2 || !truncated {
		t.Fatalf("limited paths = %d, truncated = %t", len(paths), truncated)
	}
}

func testFlowRetentionPath(nodeIDs, edgeKinds []string, confidence float64) flowPath {
	path := flowPath{Confidence: confidence, State: querypolicy.StateResolved, Classification: basetypes.ValueProofCandidate}
	for _, id := range nodeIDs {
		path.Nodes = append(path.Nodes, &graphview.Node{ID: id})
	}
	for index, kind := range edgeKinds {
		path.Edges = append(path.Edges, &graphview.Relation{From: nodeIDs[index], To: nodeIDs[index+1], Kind: kind})
	}
	return path
}
