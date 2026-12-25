// Package engine composes portable rule scanning, frozen plans and deterministic result selection.
package engine

import (
	"slices"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/pkg/textsearch"
	"github.com/winezer0/codeindex/ruleengine"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// Resources borrows the caller's shared graph owner and optional native expansion capability.
// Engine never closes the Session or opens another graph backend.
type Resources struct {
	Session *queryserv.Session
}

// Engine executes caller-owned rules through the public native scanning authority.
type Engine struct {
	resources Resources
	rules     *rule.RuleSet
	config    EngineConfig
}

// New creates an independently configured scanner over one caller-owned query Session.
func New(resources Resources, rules *rule.RuleSet, configs ...EngineConfig) *Engine {
	config := NewEngineConfig()
	if len(configs) > 0 {
		config = configs[0]
	}
	if config.QueryDedup == "" && config.QueryDedupSteps == nil {
		config.QueryDedup = chaindedup.QueryBalanced
	}
	config.QueryDedupSteps = slices.Clone(config.QueryDedupSteps)
	config.MaxCallFlowDepth = pathmatch.EffectiveDepth(0, config.MaxCallFlowDepth)
	config.MaxTaintDepth = pathmatch.EffectiveDepth(0, config.MaxTaintDepth)
	return &Engine{resources: resources, rules: rules.Clone(), config: config}
}

// Session returns the borrowed graph owner for composition and lifecycle checks.
func (e *Engine) Session() *queryserv.Session {
	if e == nil {
		return nil
	}
	return e.resources.Session
}

// SourceRoot returns the configured source inventory root.
func (e *Engine) SourceRoot() string { return e.config.SourceRoot }

// CallFlowDepth returns the default call traversal depth.
func (e *Engine) CallFlowDepth() int { return e.config.MaxCallFlowDepth }

// TaintDepth returns the default taint traversal depth.
func (e *Engine) TaintDepth() int { return e.config.MaxTaintDepth }

// RegexFileWorkers returns the source-search worker bound.
func (e *Engine) RegexFileWorkers() int { return e.config.RegexFileWorkers }

// TextSearchBudget returns the effective shared source-search limits.
func (e *Engine) TextSearchBudget() textsearch.Budget {
	return textsearch.Budget{MaxFileBytes: e.config.TextMaxFileBytes, MaxTotalBytes: e.config.TextMaxTotalBytes,
		MaxFiles: e.config.TextMaxFiles, MaxMatchesPerPattern: e.config.TextMaxMatchesPerPattern,
		MaxPatternChecks: e.config.TextMaxPatternChecks, Workers: e.config.RegexFileWorkers, QueueSize: e.config.TextQueueSize}
}

// scanRequest configures the single native execution entrypoint for all engine APIs.
func (e *Engine) scanRequest(rules []*rule.Rule) ruleengine.Request {
	budget := e.config.FlowBudget
	return ruleengine.Request{
		Code:    codematch.Request{Root: e.config.SourceRoot, Rules: rules, Budget: e.TextSearchBudget()},
		Session: e.resources.Session, Workers: e.config.RuleWorkers,
		Options: toolscontract.FlowQueryOptions{MaxDepth: budget.MaxDepth, MaxNodes: budget.MaxNodes, ScanBudget: budget.MaxEdges,
			Limit: budget.MaxPaths, MaxStates: budget.MaxStates, MaxFanout: budget.MaxFanout, MaxCandidateBranches: budget.MaxCandidates, MaxNodeOccurrences: budget.MaxNodeOccurrences},
		Policy: &ruleengine.FlowPolicy{
			CallDepth: e.config.MaxCallFlowDepth, TaintDepth: e.config.MaxTaintDepth,
		},
	}
}
