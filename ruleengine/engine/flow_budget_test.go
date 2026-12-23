package engine

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestFlowBudgetMapping preserves every explicit query limit at the public engine boundary.
func TestFlowBudgetMapping(t *testing.T) {
	config := NewEngineConfig()
	config.FlowBudget = toolscontract.FlowQueryBudget{MaxDepth: 1, MaxNodes: 2, MaxEdges: 3, MaxPaths: 4, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7, MaxNodeOccurrences: 3}
	scanner := New(Resources{}, &rule.RuleSet{}, config)
	want := toolscontract.FlowQueryOptions{MaxDepth: 1, MaxNodes: 2, ScanBudget: 3, Limit: 4, MaxStates: 5, MaxFanout: 6, MaxCandidateBranches: 7, MaxNodeOccurrences: 3}
	if got := scanner.scanRequest(nil).Options; !reflect.DeepEqual(got, want) {
		t.Fatalf("options=%+v want=%+v", got, want)
	}
}

// TestValidateFlowBudget rejects negative limits instead of silently replacing them with defaults.
func TestValidateFlowBudget(t *testing.T) {
	for _, name := range []string{"depth", "nodes", "edges", "paths", "states", "fanout", "candidates", "node_occurrences"} {
		t.Run(name, func(t *testing.T) {
			config := NewEngineConfig()
			fields := map[string]*int{"depth": &config.FlowBudget.MaxDepth, "nodes": &config.FlowBudget.MaxNodes,
				"edges": &config.FlowBudget.MaxEdges, "paths": &config.FlowBudget.MaxPaths, "states": &config.FlowBudget.MaxStates,
				"fanout": &config.FlowBudget.MaxFanout, "candidates": &config.FlowBudget.MaxCandidates, "node_occurrences": &config.FlowBudget.MaxNodeOccurrences}
			*fields[name] = -1
			scanner := New(Resources{}, &rule.RuleSet{}, config)
			if err := scanner.ValidateModes(); err == nil || err.Error() != invalidOptionsMessage {
				t.Fatalf("negative %s accepted: %v", name, err)
			}
		})
	}
}
