package engine

import (
	"log/slog"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/ruleengine/extractor"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	defaultMaxCallFlowDepth         = 24
	defaultMaxTaintDepth            = 24
	defaultContextLines             = 5
	defaultRegexFileWorkers         = 4
	defaultRuleWorkers              = 3
	defaultTextMaxFileBytes         = int64(1 << 20)
	defaultTextMaxTotalBytes        = int64(1 << 30)
	defaultTextMaxFiles             = 1_000_000
	defaultTextMaxMatchesPerPattern = 1000
	defaultTextMaxPatternChecks     = int64(10_000_000)
	defaultTextQueueSize            = 16
)

// EngineConfig defines all immutable runtime configuration for an Engine.
type EngineConfig struct {
	// FlowBudget preserves explicit native traversal limits; zero fields use query defaults.
	FlowBudget toolscontract.FlowQueryBudget
	// ExpansionBudget bounds the follow-up value-flow discovery used by native Rule execution.
	// Zero fields use bounded defaults while traversal depth follows the selected Rule.
	ExpansionBudget          enrichment.FullValueFlowBudget
	MaxCallFlowDepth         int
	MaxTaintDepth            int
	ContextLines             int
	SourceRoot               string
	Extractor                extractor.Extractor
	PathRetention            PathRetentionPolicy
	RegexFileWorkers         int
	TextMaxFileBytes         int64
	TextMaxTotalBytes        int64
	TextMaxFiles             int
	TextMaxMatchesPerPattern int
	TextMaxPatternChecks     int64
	TextQueueSize            int
	RuleWorkers              int
	Logger                   *slog.Logger
}

// DefaultEngineConfig returns the standard Engine configuration values.
func DefaultEngineConfig() EngineConfig {
	return EngineConfig{
		MaxCallFlowDepth:         defaultMaxCallFlowDepth,
		MaxTaintDepth:            defaultMaxTaintDepth,
		ContextLines:             defaultContextLines,
		PathRetention:            PathRetentionConservative,
		RegexFileWorkers:         defaultRegexFileWorkers,
		TextMaxFileBytes:         defaultTextMaxFileBytes,
		TextMaxTotalBytes:        defaultTextMaxTotalBytes,
		TextMaxFiles:             defaultTextMaxFiles,
		TextMaxMatchesPerPattern: defaultTextMaxMatchesPerPattern,
		TextMaxPatternChecks:     defaultTextMaxPatternChecks,
		TextQueueSize:            defaultTextQueueSize,
		RuleWorkers:              defaultRuleWorkers,
	}
}

// NewEngineConfig returns an independently mutable copy of the default configuration.
func NewEngineConfig() EngineConfig {
	return DefaultEngineConfig()
}
