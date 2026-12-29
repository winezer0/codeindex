package toolscontract

import "github.com/winezer0/parser/basetypes"

type SymbolResolutionState string

const (
	SymbolResolutionStateExact                 SymbolResolutionState = "exact"
	SymbolResolutionStateAmbiguous             SymbolResolutionState = "ambiguous"
	SymbolResolutionStateFuzzy                 SymbolResolutionState = "fuzzy"
	SymbolResolutionStateConstrainedCandidates SymbolResolutionState = "constrained_candidates"
	SymbolResolutionStateNoMatch               SymbolResolutionState = "no_match"
	SymbolResolutionStateIncomplete            SymbolResolutionState = "incomplete"
	DefaultSymbolCandidateLimit                                      = 50
)

// SearchSymbolsRequest configures symbol search.
type SearchSymbolsRequest struct {
	Query       string               `json:"query"`
	Limit       int                  `json:"limit,omitempty"`
	RepoPrefix  string               `json:"repo_prefix,omitempty"`
	WorkspaceID string               `json:"workspace_id,omitempty"`
	ProjectID   string               `json:"project_id,omitempty"`
	ScopeID     string               `json:"scope_id,omitempty"`
	Package     string               `json:"package,omitempty"`
	Language    string               `json:"language,omitempty"`
	Kinds       []basetypes.NodeKind `json:"kinds,omitempty"`
}

// SearchCodeRequest configures graph-aware hybrid code search.
type SearchCodeRequest struct {
	Query       string               `json:"query"`
	Limit       int                  `json:"limit,omitempty"`
	RepoPrefix  string               `json:"repo_prefix,omitempty"`
	WorkspaceID string               `json:"workspace_id,omitempty"`
	ProjectID   string               `json:"project_id,omitempty"`
	ScopeID     string               `json:"scope_id,omitempty"`
	Package     string               `json:"package,omitempty"`
	Language    string               `json:"language,omitempty"`
	Kinds       []basetypes.NodeKind `json:"kinds,omitempty"`
}

// SymbolSearchHit is a ranked symbol search result.
type SymbolSearchHit struct {
	Node            NodeInfo              `json:"node"`
	Score           float64               `json:"score"`
	InEdges         []EdgeInfo            `json:"in_edges,omitempty"`
	OutEdges        []EdgeInfo            `json:"out_edges,omitempty"`
	ResolutionState SymbolResolutionState `json:"resolution_state,omitempty"`
	CandidateCount  int                   `json:"candidate_count,omitempty"`
	Recommended     bool                  `json:"recommended,omitempty"`
}

// ResolveSymbolCandidatesRequest configures deterministic endpoint resolution.
type ResolveSymbolCandidatesRequest struct {
	Query string      `json:"query"`
	Scope ScopeFilter `json:"scope,omitempty"`
	Limit int         `json:"limit,omitempty"`
}

// SymbolCandidate is one exact or identity-constrained graph symbol.
type SymbolCandidate struct {
	Node                NodeInfo `json:"node"`
	MatchReason         string   `json:"match_reason,omitempty"`
	Evidence            []string `json:"evidence,omitempty"`
	ExactMatch          bool     `json:"exact_match"`
	QualifiedIdentity   bool     `json:"qualified_identity"`
	IdentityConstrained bool     `json:"identity_constrained"`
}

// ResolveSymbolCandidatesResult distinguishes exact, constrained, missing, and incomplete resolution.
type ResolveSymbolCandidatesResult struct {
	ResolutionState SymbolResolutionState `json:"resolution_state"`
	Candidates      []SymbolCandidate     `json:"candidates,omitempty"`
	CandidateCount  int                   `json:"candidate_count"`
	Truncated       bool                  `json:"truncated"`
}

// CodeSearchHit is a hybrid search result with recall provenance.
type CodeSearchHit struct {
	Node         NodeInfo   `json:"node"`
	Score        float64    `json:"score"`
	MatchStages  []string   `json:"match_stages,omitempty"`
	MatchedTerms []string   `json:"matched_terms,omitempty"`
	InEdges      []EdgeInfo `json:"in_edges,omitempty"`
	OutEdges     []EdgeInfo `json:"out_edges,omitempty"`
}

// GrepCodeRequest configures bounded raw repository text search.
type GrepCodeRequest struct {
	Pattern         string   `json:"pattern"`
	Path            string   `json:"path,omitempty"`
	Glob            string   `json:"glob,omitempty"`
	CaseInsensitive bool     `json:"case_insensitive,omitempty"`
	MaxResults      int      `json:"max_results,omitempty"`
	AllowedPaths    []string `json:"allowed_paths,omitempty"` // Repository-root-relative file allowlist.
}

// GrepCodeMatch is one raw text search match.
// FilePath is repository-root-relative regardless of the request's search path.
type GrepCodeMatch struct {
	FilePath string `json:"file_path"`
	Line     int    `json:"line"`
	Content  string `json:"content"`
}

// GrepCodeResult contains raw matches and bounded-search state.
type GrepCodeResult struct {
	Matches   []GrepCodeMatch `json:"matches,omitempty"`
	Truncated bool            `json:"truncated"`
}
