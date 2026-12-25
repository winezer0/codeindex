package engine

import (
	"reflect"
	"sort"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestSelectFindingsCoverageBoundaries checks supplied occurrence facts through the ordered pipeline.
func TestSelectFindingsCoverageBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		change func(*types.Finding)
		want   []string
	}{
		{"different call location", func(f *types.Finding) { f.Path[0].Edge.Line = 99 }, []string{"first", "second"}},
		{"argument slot", func(f *types.Finding) { f.Path[0].Edge.ArgIndex = 2; f.Path[0].Edge.HasArgIndex = true }, []string{"first", "second"}},
		{"return slot", func(f *types.Finding) { f.Path[0].Edge.ReturnPosition = 1; f.Path[0].Edge.HasReturnPosition = true }, []string{"first", "second"}},
		{"root", func(f *types.Finding) { f.RootID = "other" }, []string{"first", "second"}},
		{"rule ID", func(f *types.Finding) { f.RuleID = "other" }, []string{"first", "second"}},
		{"display name", func(f *types.Finding) { f.RuleName = "other" }, []string{"first"}},
		{"query shape", func(f *types.Finding) { f.QueryShape = types.QueryShapeSinkOnly }, []string{"first", "second"}},
		{"edge kind", func(f *types.Finding) { f.Path[0].Edge.Kind = "spawns" }, []string{"first", "second"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, policy := range []chaindedup.QueryScheme{chaindedup.QuerySemantic, chaindedup.QueryCovered} {
				first := nodeSequenceFinding("rule", .9, "first", "a", "b")
				second := nodeSequenceFinding("rule", .9, "second", "a", "b")
				first.Path[0].Edge = &toolscontract.EdgeInfo{Kind: "calls"}
				second.Path[0].Edge = &toolscontract.EdgeInfo{Kind: "calls"}
				tt.change(second)
				config := DefaultEngineConfig()
				config.QueryDedup = policy
				engine := &Engine{config: config}
				result := engine.mustSelectFindings([]*types.Finding{second, first})
				got := make([]string, 0, len(result))
				for _, f := range result {
					got = append(got, f.Message)
				}
				sort.Strings(got)
				if !reflect.DeepEqual(got, tt.want) {
					t.Fatalf("policy %s: got %v, want %v", policy, got, tt.want)
				}
			}
		})
	}
}
