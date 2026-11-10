package engine

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestFlowBudgetMapping preserves every explicit query limit at the public engine boundary.
func TestFlowBudgetMapping(t *testing.T) {
	config := NewEngineConfig()
	config.FlowBudget = toolscontract.FlowQueryBudget{MaxDepth: 1, MaxNodes: 2, MaxEdges: 3, MaxPaths: 4, MaxStates: 5, MaxFanout: 6, MaxCandidates: 7}
	scanner := New(Resources{}, &rule.RuleSet{}, config)
	want := toolscontract.FlowQueryOptions{MaxDepth: 1, MaxNodes: 2, ScanBudget: 3, Limit: 4, MaxStates: 5, MaxFanout: 6, MaxCandidateBranches: 7}
	if got := scanner.scanRequest(nil).Options; !reflect.DeepEqual(got, want) {
		t.Fatalf("options=%+v want=%+v", got, want)
	}
}

// TestExpansionBudgetMapping passes discovery limits without overriding each Rule's own depth.
func TestExpansionBudgetMapping(t *testing.T) {
	config := NewEngineConfig()
	config.ExpansionBudget = enrichment.FullValueFlowBudget{
		MaxCandidates: 128, MaxTraversalNodes: 1024, MaxTraversalEdges: 2048,
	}
	scanner := New(Resources{}, &rule.RuleSet{}, config)
	policy := scanner.scanRequest(nil).Policy
	if policy == nil || policy.ExpansionBudget == nil || !reflect.DeepEqual(*policy.ExpansionBudget, config.ExpansionBudget) {
		t.Fatalf("expansion policy=%+v want=%+v", policy, config.ExpansionBudget)
	}
	current := &rule.Rule{MaxDepth: 24}
	if got := policy.Budget(current).MaxTraversalDepth; got != current.MaxDepth {
		t.Fatalf("expansion depth=%d want Rule depth=%d", got, current.MaxDepth)
	}
}

// TestValidateFlowBudget rejects negative limits instead of silently replacing them with defaults.
func TestValidateFlowBudget(t *testing.T) {
	for _, name := range []string{"depth", "nodes", "edges", "paths", "states", "fanout", "candidates"} {
		t.Run(name, func(t *testing.T) {
			config := NewEngineConfig()
			fields := map[string]*int{"depth": &config.FlowBudget.MaxDepth, "nodes": &config.FlowBudget.MaxNodes,
				"edges": &config.FlowBudget.MaxEdges, "paths": &config.FlowBudget.MaxPaths, "states": &config.FlowBudget.MaxStates,
				"fanout": &config.FlowBudget.MaxFanout, "candidates": &config.FlowBudget.MaxCandidates}
			*fields[name] = -1
			scanner := New(Resources{}, &rule.RuleSet{}, config)
			if err := scanner.ValidateModes(); err == nil || err.Error() != invalidOptionsMessage {
				t.Fatalf("negative %s accepted: %v", name, err)
			}
		})
	}
}

// TestValidateExpansionBudget rejects invalid expansion limits before execution.
func TestValidateExpansionBudget(t *testing.T) {
	for _, name := range []string{"candidates", "depth", "nodes", "edges", "fanout", "value_edges", "complexity", "loop_depth"} {
		t.Run(name, func(t *testing.T) {
			config := NewEngineConfig()
			fields := map[string]*int{
				"candidates":  &config.ExpansionBudget.MaxCandidates,
				"depth":       &config.ExpansionBudget.MaxTraversalDepth,
				"nodes":       &config.ExpansionBudget.MaxTraversalNodes,
				"edges":       &config.ExpansionBudget.MaxTraversalEdges,
				"fanout":      &config.ExpansionBudget.MaxFunctionFanout,
				"value_edges": &config.ExpansionBudget.MaxValueFlowEdges,
				"complexity":  &config.ExpansionBudget.MaxFunctionComplexity,
				"loop_depth":  &config.ExpansionBudget.MaxLoopDepth,
			}
			*fields[name] = -1
			scanner := New(Resources{}, &rule.RuleSet{}, config)
			if err := scanner.ValidateModes(); err == nil || err.Error() != invalidOptionsMessage {
				t.Fatalf("negative expansion %s accepted: %v", name, err)
			}
		})
	}
}
