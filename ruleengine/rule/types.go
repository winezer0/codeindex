// Package rule defines portable matching rules independently of graph backends and model providers.
package rule

import "github.com/winezer0/codeindex/ruleengine/severity"

// RuleMode represents a rule run mode enum.
type RuleMode string

const (
	// ModeCF call chain tracing.
	ModeCF RuleMode = "call"
	// ModeTF taint propagation.
	ModeTF RuleMode = "taint"
	// ModeNone indicates that the rule has no graph-flow semantics.
	ModeNone RuleMode = "direct"
)

// LocateKind controls how a rule locates its endpoints or evidence.
// NODE resolves graph nodes by name/qualified name/file path; CODE scans source text.
type LocateKind string

const (
	LocateNode LocateKind = "NODE"
	LocateCode LocateKind = "CODE"
)

// Severity represents a severity level.
type Severity = severity.Level

const (
	SeverityCritical = severity.Critical
	SeverityHigh     = severity.High
	SeverityMedium   = severity.Medium
	SeverityLow      = severity.Low
	SeverityInfo     = severity.Info
)

// SeverityRank returns the immutable severity ordering and whether it is valid.
func SeverityRank(level Severity) (int, bool) {
	return severity.Rank(level)
}

// Category represents a vulnerability category.
type Category string

const (
	CategoryCommandInjection  Category = "command_injection"
	CategorySQLInjection      Category = "sql_injection"
	CategoryXSS               Category = "xss"
	CategoryPathTraversal     Category = "path_traversal"
	CategorySSRF              Category = "ssrf"
	CategoryCodeExecution     Category = "code_execution"
	CategoryDeserialization   Category = "deserialization"
	CategoryCryptoMisuse      Category = "crypto_misuse"
	CategorySensitiveDataLeak Category = "sensitive_data_leak"
	CategoryFileOperation     Category = "file_operation"
	CategoryNetworkBind       Category = "network_bind"
	CategoryAuthBypass        Category = "auth_bypass"
	CategoryRaceCondition     Category = "race_condition"
)
