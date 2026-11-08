package ruleengine

import (
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const neighborhoodPathLimit = 100

// FlowPolicy defines mode-specific depth and bounded optional expansion for portable scanners.
type FlowPolicy struct {
	CallDepth       int
	TaintDepth      int
	ExpansionBudget *enrichment.FullValueFlowBudget
}

// Budget preserves explicit expansion bounds and otherwise follows the selected query depth.
func (policy FlowPolicy) Budget(current *rule.Rule) enrichment.FullValueFlowBudget {
	depth := policy.CallDepth
	if current.GetMode() == rule.ModeTF {
		depth = policy.TaintDepth
	}
	depth = pathmatch.EffectiveDepth(current.MaxDepth, depth)
	budget := enrichment.DefaultFullValueFlowBudget()
	if policy.ExpansionBudget != nil {
		budget = *policy.ExpansionBudget
	} else {
		budget.MaxTraversalDepth = depth
	}
	if budget.MaxTraversalDepth <= 0 {
		budget.MaxTraversalDepth = depth
	}
	return enrichment.NormalizeFullValueFlowBudget(budget)
}

// Options keeps paired limits and one-sided exploration on the same native query policy.
func (policy FlowPolicy) Options(current *rule.Rule) toolscontract.FlowQueryOptions {
	budget := policy.Budget(current)
	if len(current.Sources) == 0 || len(current.Sinks) == 0 {
		depth := policy.CallDepth
		if current.GetMode() == rule.ModeTF {
			depth = policy.TaintDepth
		}
		return toolscontract.FlowQueryOptions{MaxDepth: pathmatch.EffectiveDepth(current.MaxDepth, depth), Limit: neighborhoodPathLimit}
	}
	return toolscontract.FlowQueryOptions{MaxDepth: budget.MaxTraversalDepth, MaxNodes: budget.MaxTraversalNodes, MaxCandidateBranches: budget.MaxCandidates}
}
