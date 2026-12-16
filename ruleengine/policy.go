package ruleengine

import (
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	neighborhoodPathLimit         = 100
	defaultFlowQueryMaxNodes      = 256
	defaultFlowQueryMaxCandidates = 64
)

// FlowPolicy defines mode-specific depth and bounded reads for portable scanners.
type FlowPolicy struct {
	CallDepth  int
	TaintDepth int
}

// Options keeps paired limits and one-sided exploration on the same native query policy.
func (policy FlowPolicy) Options(current *rule.Rule) toolscontract.FlowQueryOptions {
	depth := policy.CallDepth
	if current.GetMode() == rule.ModeTF {
		depth = policy.TaintDepth
	}
	depth = pathmatch.EffectiveDepth(current.MaxDepth, depth)
	if len(current.Sources) == 0 || len(current.Sinks) == 0 {
		return toolscontract.FlowQueryOptions{MaxDepth: depth, Limit: neighborhoodPathLimit}
	}
	return toolscontract.FlowQueryOptions{MaxDepth: depth, MaxNodes: defaultFlowQueryMaxNodes, MaxCandidateBranches: defaultFlowQueryMaxCandidates}
}
