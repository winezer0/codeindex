// Package finding defines portable deterministic scanner results.
//
// All strategy packages (pathmatch, regexscan) and the orchestration layer (engine)
// depend on this package for Finding and related structures, avoiding circular imports.
package finding

import (
	"github.com/winezer0/codeindex/ruleengine/evidencekind"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// QueryShape identifies whether a finding came from a paired path query or
// from an explicitly one-sided exploration.
type QueryShape string

const (
	QueryShapePair       QueryShape = "pair"
	QueryShapeSourceOnly QueryShape = "source_only"
	QueryShapeSinkOnly   QueryShape = "sink_only"
)

// Finding represents a complete audit finding.
type Finding struct {
	RuleID          string                         `json:"rule_id"`
	RuleName        string                         `json:"rule_name"`
	RuleType        rule.RuleMode                  `json:"rule_type"`
	Locate          rule.LocateKind                `json:"locate,omitempty"`
	Severity        rule.Severity                  `json:"severity"`
	Category        rule.Category                  `json:"category"`
	Message         string                         `json:"message"`
	Confidence      float64                        `json:"confidence"`
	ResolutionState basetypes.QueryResolutionState `json:"resolution_state,omitempty"`

	// Description carries rule guidance, never established source facts.
	Description      string            `json:"description,omitempty"`
	ConfirmationKind evidencekind.Kind `json:"confirmation_kind"`

	// Involved function nodes
	Subject *toolscontract.NodeInfo `json:"subject,omitempty"`
	Target  *toolscontract.NodeInfo `json:"target,omitempty"`

	// Audit path (call chain / taint chain)
	Path           []PathHop  `json:"path,omitempty"`
	RootID         string     `json:"root_id,omitempty"`
	QueryShape     QueryShape `json:"query_shape,omitempty"`
	SourceProven   bool       `json:"source_proven,omitempty"`
	SourcePatterns []string   `json:"source_patterns,omitempty"`

	// Source code snippets
	SourceSnippets []SourceSnippet `json:"source_snippets,omitempty"`

	// MinOrigin is the weakest graph provenance in the retained path.
	MinOrigin string `json:"min_origin,omitempty"`

	// GraphGaps records bounded-query uncertainty associated with this path.
	// An empty path result must not be interpreted as confirmed unreachable.
	GraphGaps []toolscontract.Gap `json:"graph_gaps,omitempty"`

	// Gadget middleware node names matched in the path.
	Gadgets []string `json:"gadgets,omitempty"`

	// ========== CODE matching fields ==========
	MatchedText string `json:"matched_text,omitempty"`
	ContextText string `json:"context_text,omitempty"`
	FilePath    string `json:"file_path,omitempty"`
	StartLine   int    `json:"start_line,omitempty"`
	EndLine     int    `json:"end_line,omitempty"`
	StartColumn int    `json:"start_column,omitempty"` // One-based UTF-8 byte column.
	EndColumn   int    `json:"end_column,omitempty"`   // One-based UTF-8 byte column.
	PatternUsed string `json:"pattern_used,omitempty"`

	// Code anchor evidence keeps exact, traversal, and TF carrier nodes separate.
	LocationSource   string   `json:"location_source,omitempty"`
	MatchedNodeID    string   `json:"matched_node_id,omitempty"`
	TraversalNodeID  string   `json:"traversal_node_id,omitempty"`
	CarrierNodeID    string   `json:"carrier_node_id,omitempty"`
	AnchorRole       string   `json:"anchor_role,omitempty"`
	EvidenceStatus   string   `json:"evidence_status,omitempty"`
	CandidateNodeIDs []string `json:"candidate_node_ids,omitempty"`
}

// PathHop represents a single hop in the audit path (Node -> Edge -> Node).
type PathHop struct {
	From *toolscontract.NodeInfo `json:"from,omitempty"`
	Edge *toolscontract.EdgeInfo `json:"edge"`
	To   *toolscontract.NodeInfo `json:"to,omitempty"`
}

// SourceSnippet represents a source code snippet.
type SourceSnippet struct {
	FilePath  string `json:"file_path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Content   string `json:"content"`
	Language  string `json:"language"`
}

// BindRule preserves the complete rule contract on every scanner result.
func (finding *Finding) BindRule(current *rule.Rule) {
	finding.RuleID = current.ID
	finding.RuleName = current.Name
	finding.RuleType = current.GetMode()
	finding.Locate = current.GetLocate()
	finding.Severity = current.Severity
	finding.Category = current.Category
	finding.Description = current.Description
	finding.ConfirmationKind = current.ConfirmationKind
}
