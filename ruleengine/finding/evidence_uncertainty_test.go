package finding

import (
	"errors"
	"github.com/winezer0/codeindex/ruleengine/codegraph"
	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"testing"
)

func TestEvidenceUncertainRequiresCompletedQuery(t *testing.T) {
	fixture := func() *RuleExecutionError {
		return &RuleExecutionError{Node: &graphmatch.Execution{
			Prepared: graphmatch.Prepared{SnapshotIdentity: "snapshot"},
			Pair: &pathmatch.PairResult{FlowPathResult: toolscontract.FlowPathResult{
				FlowEvidence: toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Gaps: []toolscontract.Gap{{ID: "gap", Code: "opaque_value_flow"}}},
				Pairs:        []toolscontract.FlowPairResult{{SourceID: "source", TargetID: "sink", State: toolscontract.FlowPairIncomplete, GapIDs: []string{"gap"}}},
			}}, Candidates: pathmatch.Candidates{Incomplete: true},
		}}
	}
	for _, test := range []struct {
		name   string
		mutate func(*RuleExecutionError)
		want   bool
	}{
		{"retained semantic gap", func(*RuleExecutionError) {}, true},
		{"backend failure", func(e *RuleExecutionError) { e.Cause = errors.New("read failed") }, false},
		{"preparation loss", func(e *RuleExecutionError) { e.Node.Prepared.Incomplete = true }, false},
		{"missing node", func(e *RuleExecutionError) { e.Node.Candidates.MissingNodeIDs = []string{"lost"} }, false},
		{"snapshot mismatch", func(e *RuleExecutionError) { e.Node.Pair.SnapshotIdentity = "other" }, false},
		{"endpoint loss", func(e *RuleExecutionError) { e.Node.Pair.EndpointsIncomplete = true }, false},
		{"query truncation", func(e *RuleExecutionError) { e.Node.Pair.Truncated = true }, false},
		{"gap truncation", func(e *RuleExecutionError) { e.Node.Pair.Gaps[0].Truncated = true }, false},
		{"path truncation", func(e *RuleExecutionError) { e.Node.Pair.Paths = []toolscontract.GraphPath{{Truncated: true}} }, false},
		{"unexplained incomplete", func(e *RuleExecutionError) {
			e.Node.Pair.Pairs[0].State = toolscontract.FlowPairFound
			e.Node.Pair.Gaps = nil
		}, false},
		{"unretained gap", func(e *RuleExecutionError) { e.Node.Pair.Gaps = nil }, false},
		{"not evaluated", func(e *RuleExecutionError) { e.Node.Pair.Pairs[0].State = toolscontract.FlowPairNotEvaluated }, false},
		{"failed", func(e *RuleExecutionError) { e.Node.Pair.Pairs[0].State = toolscontract.FlowPairFailed }, false},
		{"source missing", func(e *RuleExecutionError) { e.Node.Pair.Pairs[0].State = toolscontract.FlowPairSourceMissing }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := fixture()
			test.mutate(e)
			if got := e.EvidenceUncertain(); got != test.want {
				t.Fatalf("got %v want %v", got, test.want)
			}
		})
	}
}

func TestEvidenceUncertainCodeAndNeighborhood(t *testing.T) {
	query := &pathmatch.NeighborhoodResult{FlowNeighborhoodResult: toolscontract.FlowNeighborhoodResult{
		FlowEvidence: toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Gaps: []toolscontract.Gap{{ID: "gap", Code: "opaque_value_flow"}}},
		Roots:        []toolscontract.FlowRootResult{{RootID: "sink", State: toolscontract.FlowRootIncomplete, GapIDs: []string{"gap"}}},
	}}
	native := &RuleExecutionError{Code: &codegraph.Execution{Prepared: codegraph.Prepared{SnapshotIdentity: "snapshot"}, Incomplete: true,
		Flows: []codegraph.FlowExecution{{Neighborhood: query, Candidates: pathmatch.Candidates{Incomplete: true}}}}}
	if !native.EvidenceUncertain() {
		t.Fatal("CODE neighborhood gap was classified as execution failure")
	}
	query.Roots[0].State = toolscontract.FlowRootNotEvaluated
	if native.EvidenceUncertain() {
		t.Fatal("unevaluated CODE root was classified as semantic uncertainty")
	}
}
