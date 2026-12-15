// Package enrichment owns bounded deterministic graph enhancement contracts.
package enrichment

import (
	"context"
	"sort"
	"strings"
)

// FullValueFlowCandidate identifies one indexed callable eligible for full value-flow extraction.
type FullValueFlowCandidate struct {
	FilePath   string
	FunctionID string
	Language   string
	Score      float64
	Reason     string
	Evidence   []string
	GapCodes   []string
	Capability string
	Revision   string
	Ambiguous  bool
}

// FullValueFlowBudget controls optional query-time expansion and bounds its work.
// Enabled is opt-in; base value-flow queries do not depend on this policy.
type FullValueFlowBudget struct {
	Enabled               bool `yaml:"enabled"`
	MaxCandidates         int  `yaml:"max_candidates"`
	MaxTraversalDepth     int  `yaml:"max_traversal_depth"`
	MaxTraversalNodes     int  `yaml:"max_traversal_nodes"`
	MaxTraversalEdges     int  `yaml:"max_traversal_edges"`
	MaxFunctionFanout     int  `yaml:"max_function_fanout"`
	MaxValueFlowEdges     int  `yaml:"max_value_flow_edges"`
	MaxFunctionComplexity int  `yaml:"max_function_complexity"`
	MaxLoopDepth          int  `yaml:"max_loop_depth"`
}

// DefaultFullValueFlowBudget returns conservative production limits.
func DefaultFullValueFlowBudget() FullValueFlowBudget {
	return FullValueFlowBudget{
		MaxCandidates:         64,
		MaxTraversalDepth:     3,
		MaxTraversalNodes:     256,
		MaxTraversalEdges:     512,
		MaxFunctionFanout:     32,
		MaxValueFlowEdges:     5000,
		MaxFunctionComplexity: 50,
		MaxLoopDepth:          8,
	}
}

// FullValueFlowUpgrader optionally expands value-flow coverage for selected callables.
type FullValueFlowUpgrader interface {
	UpgradeFullValueFlow(context.Context, []FullValueFlowCandidate) error
}

// BudgetedFullValueFlowUpgrader optionally accepts explicit expansion limits.
type BudgetedFullValueFlowUpgrader interface {
	UpgradeFullValueFlowWithBudget(context.Context, []FullValueFlowCandidate, FullValueFlowBudget) error
}

// FullValueFlowCandidateResolver selects upgrade owners using resolved graph evidence.
type FullValueFlowCandidateResolver interface {
	ResolveFullValueFlowCandidates(context.Context, []string, FullValueFlowBudget) ([]FullValueFlowCandidate, error)
}

// NormalizeFullValueFlowBudget fills only unspecified limits with bounded
// production defaults. Callers may still lower any positive limit.
func NormalizeFullValueFlowBudget(value FullValueFlowBudget) FullValueFlowBudget {
	defaults := DefaultFullValueFlowBudget()
	if value.MaxCandidates <= 0 {
		value.MaxCandidates = defaults.MaxCandidates
	}
	if value.MaxTraversalDepth <= 0 {
		value.MaxTraversalDepth = defaults.MaxTraversalDepth
	}
	if value.MaxTraversalNodes <= 0 {
		value.MaxTraversalNodes = defaults.MaxTraversalNodes
	}
	if value.MaxTraversalEdges <= 0 {
		value.MaxTraversalEdges = defaults.MaxTraversalEdges
	}
	if value.MaxFunctionFanout <= 0 {
		value.MaxFunctionFanout = defaults.MaxFunctionFanout
	}
	if value.MaxValueFlowEdges <= 0 {
		value.MaxValueFlowEdges = defaults.MaxValueFlowEdges
	}
	if value.MaxFunctionComplexity <= 0 {
		value.MaxFunctionComplexity = defaults.MaxFunctionComplexity
	}
	if value.MaxLoopDepth <= 0 {
		value.MaxLoopDepth = defaults.MaxLoopDepth
	}
	return value
}

// NormalizeFullValueFlowCandidates removes invalid and duplicate candidates in stable order.
func NormalizeFullValueFlowCandidates(input []FullValueFlowCandidate) []FullValueFlowCandidate {
	seen := make(map[string]struct{}, len(input))
	result := make([]FullValueFlowCandidate, 0, len(input))
	for _, candidate := range input {
		candidate.FilePath = strings.TrimSpace(candidate.FilePath)
		candidate.FunctionID = strings.TrimSpace(candidate.FunctionID)
		candidate.Language = strings.TrimSpace(candidate.Language)
		candidate.Reason = strings.TrimSpace(candidate.Reason)
		candidate.Capability = strings.TrimSpace(candidate.Capability)
		candidate.Revision = strings.TrimSpace(candidate.Revision)
		candidate.GapCodes = NormalizeGapCodes(candidate.GapCodes)
		candidate.Evidence = append([]string(nil), candidate.Evidence...)
		candidate.Capability = candidateCapability(candidate)
		if candidate.FilePath == "" || candidate.FunctionID == "" {
			continue
		}
		key := CandidateIdentity(candidate)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, candidate)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].FilePath != result[j].FilePath {
			return result[i].FilePath < result[j].FilePath
		}
		if result[i].FunctionID != result[j].FunctionID {
			return result[i].FunctionID < result[j].FunctionID
		}
		if result[i].Capability != result[j].Capability {
			return result[i].Capability < result[j].Capability
		}
		if result[i].Score != result[j].Score {
			return result[i].Score > result[j].Score
		}
		return result[i].Language < result[j].Language
	})
	return result
}

// NormalizeGapCodes canonicalizes diagnostic identities without dropping unknown values.
func NormalizeGapCodes(input []string) []string {
	seen := make(map[string]struct{}, len(input))
	result := make([]string, 0, len(input))
	for _, value := range input {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
