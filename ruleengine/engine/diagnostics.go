package engine

const (
	contextCancelledCode  = "context_cancelled"
	ruleMissingCode       = "rule_missing"
	ruleMissingMessage    = "rule is absent from engine"
	matchLimitReachedCode = "match_limit_reached"
	fileReadFailedCode    = "file_read_failed"
)

const (
	contextRequiredMessage     = "scanengine: context is required"
	rulesRequiredMessage       = "scanengine: rules are required"
	planRequiredMessage        = "scanengine: scan plan is required"
	engineRequiredMessage      = "scanengine: engine is required"
	invalidOptionsMessage      = "scanengine: engine options are invalid"
	invalidRetentionMessage    = "scanengine: unsupported path retention policy %q"
	duplicateRuleMessage       = "scanengine: duplicate rule name %q"
	unsupportedModeMessage     = "scanengine: unsupported rule mode %q"
	sessionRequiredMessage     = "scanengine: shared query session is required for %s mode"
	invalidRuleMessage         = "rule %q: %w"
	sourceRootRequiredMessage  = "scanengine: source root is required for %s mode"
	sourceRootErrorMessage     = "scanengine: source root for %s mode: %w"
	sourceRootDirectoryMessage = "scanengine: source root for %s mode is not a directory"
	executionIncompleteMessage = "scanengine: execution incomplete (%d failure(s))"
	snippetExtractionMessage   = "scanengine: extract snippet %s:%d-%d: %w"
	graphExecutionFailedCode   = "graph_execution_failed"
	ruleExecutionFailedCode    = "rule_execution_failed"
)
