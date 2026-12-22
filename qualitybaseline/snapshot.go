package qualitybaseline

import "github.com/winezer0/codeindex/graph/graphquery"

// Snapshot is a versioned local record for comparing one real fixture run.
// It is intentionally detached from graph persistence and CI pass/fail policy.
type Snapshot struct {
	SchemaVersion    int                   `json:"schema_version"`
	CodeVersion      string                `json:"code_version"`
	FixtureVersion   string                `json:"fixture_version"`
	Platform         string                `json:"platform"`
	Backend          string                `json:"backend"`
	SemanticMode     AnalysisMode          `json:"semantic_mode"`
	AnalysisContract string                `json:"analysis_contract"`
	Expected         Expectations          `json:"expected"`
	Observed         Observation           `json:"observed"`
	Metrics          Metrics               `json:"metrics"`
	Candidates       CandidateStats        `json:"candidates"`
	QueryStats       graphquery.QueryStats `json:"query_stats"`
}
