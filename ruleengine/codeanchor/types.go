package codeanchor

import (
	"context"

	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// Source borrows native catalog and callable queries from one active public Session read pass.
type Source interface {
	QueryNodes(context.Context, toolscontract.NodeCatalogRequest) (toolscontract.NodeCatalogResult, error)
	FindEnclosingCallableByRange(context.Context, toolscontract.EnclosingCallableRangeRequest) (toolscontract.EnclosingCallableResult, error)
}

// SourceRange is a project-coordinate range with one-based UTF-8 byte columns.
type SourceRange struct {
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
	StartCol  int    `json:"start_col,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	EndCol    int    `json:"end_col,omitempty"`
}

// RangeRelation describes how a graph node relates to the matched source range.
type RangeRelation string

const (
	// RelationExact means the node starts and ends on the matched lines.
	RelationExact RangeRelation = "exact"
	// RelationContained means the node is narrower than the matched range.
	RelationContained RangeRelation = "contained"
	// RelationEnclosing means the node encloses the matched range.
	RelationEnclosing RangeRelation = "enclosing"
	// RelationContainer means the node is a structural file or package container.
	RelationContainer RangeRelation = "container"
)

const (
	// StatusMatched means at least one graph node precisely overlaps the range.
	StatusMatched = "matched"
	// StatusCallableFallback means only an enclosing callable was resolved.
	StatusCallableFallback = "callable_fallback"
	// StatusCodeOnly means no graph node could be resolved.
	StatusCodeOnly = "code_only"
)

// Candidate is one graph-node interpretation of a source range.
type Candidate struct {
	MatchedNode    *toolscontract.NodeInfo
	CallableNode   *toolscontract.NodeInfo
	Relation       RangeRelation
	LocationSource string
	MatchScore     int
	IsValueNode    bool
}

// Binding keeps exact evidence separate from the node used for graph traversal.
type Binding struct {
	MatchedNodeID   string
	TraversalNodeID string
	CarrierNodeID   string
	Role            rule.EndpointRole
	LocationSource  string
	EvidenceStatus  string
	GapCodes        []string
}

// ResolveRequest describes one source-range resolution request.
type ResolveRequest struct {
	Range         SourceRange
	SourceRoot    string
	WorkspaceID   string
	RepoPrefix    string
	ProjectID     string
	ScopeID       string
	MaxCandidates int
	MaxNodes      int
}

// Resolution is the bounded result of source-range resolution.
type Resolution struct {
	Catalog            toolscontract.CatalogPageResult
	EligibleCandidates int
	Candidates         []Candidate
	Status             string
	GapCodes           []string
}

// Resolve resolves one source range into bounded graph candidates.
func Resolve(ctx context.Context, source Source, request ResolveRequest) (Resolution, error) {
	return resolve(ctx, source, request)
}

// Bind converts a candidate into a role-aware graph binding.
func Bind(candidate Candidate, role rule.EndpointRole) Binding {
	return bind(candidate, role)
}

// CandidateIDs returns stable IDs of all resolved candidates.
func (r Resolution) CandidateIDs() []string {
	ids := make([]string, 0, len(r.Candidates))
	seen := make(map[string]struct{}, len(r.Candidates))
	for _, candidate := range r.Candidates {
		node := candidate.MatchedNode
		if node == nil {
			node = candidate.CallableNode
		}
		if node == nil || node.ID == "" {
			continue
		}
		if _, ok := seen[node.ID]; ok {
			continue
		}
		seen[node.ID] = struct{}{}
		ids = append(ids, node.ID)
	}
	return ids
}
