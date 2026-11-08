package ruleengine

import (
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestScanPolicyPreservesExplicitOptions prevents policy defaults from replacing caller identity or bounds.
func TestScanPolicyPreservesExplicitOptions(t *testing.T) {
	for _, stale := range []bool{false, true} {
		name := "explicit budget"
		if stale {
			name = "stale snapshot"
		}
		t.Run(name, func(t *testing.T) {
			owner, root := scanSession(t)
			current := validRule(rule.LocateNode, rule.ModeCF)
			current.Sources = []string{"Source"}
			options := toolscontract.FlowQueryOptions{MaxDepth: 1, MaxNodes: 1, ScanBudget: 1, Limit: 1, MaxStates: 1, MaxFanout: 1, MaxCandidateBranches: 1}
			if stale {
				options.ExpectedSnapshotIdentity = "old-graph-snapshot"
			}
			request := Request{Session: owner, Code: codematch.Request{Root: root, Rules: []*rule.Rule{current}}, Options: options}
			baseline := Scan(t.Context(), request).Rules[0]
			request.Policy = &FlowPolicy{CallDepth: 24, TaintDepth: 24}
			actual := Scan(t.Context(), request).Rules[0]
			if stale {
				if !errors.Is(actual.Error, toolscontract.ErrRevisionMismatch) || actual.Node.Pair != nil || !actual.Incomplete {
					t.Fatalf("stale identity accepted: %+v", actual)
				}
				return
			}
			if baseline.Node.Pair == nil || actual.Node.Pair == nil {
				t.Fatalf("missing query evidence: baseline=%+v actual=%+v", baseline, actual)
			}
			if !reflect.DeepEqual(baseline.Node.Pair, actual.Node.Pair) || baseline.Incomplete != actual.Incomplete {
				t.Fatalf("explicit bounded evidence changed: baseline=%+v actual=%+v", baseline.Node.Pair, actual.Node.Pair)
			}
			if actual.Node.Pair.Budget.MaxDepth != 1 || actual.Node.Pair.Budget.MaxNodes != 1 || actual.Node.Pair.Budget.MaxEdges != 1 {
				t.Fatalf("caller bounds lost: %+v", actual.Node.Pair.Budget)
			}
		})
	}
}
