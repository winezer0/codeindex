package finding

import (
	"fmt"

	"github.com/winezer0/codeindex/ruleengine/codeanchor"
	"github.com/winezer0/codeindex/ruleengine/codematch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	textMessage     = "match %q: %s:%d"
	textLocation    = "text_match"
	maxMatchRunes   = 100
	maxContextRunes = 200
	truncatedSuffix = "..."
	// QueryIncompleteCode marks text retained after a partial graph execution.
	QueryIncompleteCode = "graph_query_incomplete"
)

// FromText preserves one occurrence's original range and rule endpoint role.
func FromText(current *rule.Rule, match codematch.Match) *Finding {
	text := match.Text
	path := basetypes.NormalizePhysicalPath(text.FilePath)
	result := &Finding{
		Message: fmt.Sprintf(textMessage, match.Pattern, path, text.StartLine), Confidence: 1,
		MatchedText: truncate(text.MatchedText, maxMatchRunes), ContextText: truncate(text.ContextText, maxContextRunes),
		FilePath: path, StartLine: text.StartLine, EndLine: text.EndLine,
		StartColumn: text.StartColumn, EndColumn: text.EndColumn, PatternUsed: match.Pattern,
		LocationSource: textLocation, AnchorRole: string(match.Role), EvidenceStatus: toolscontract.FlowPathCandidate,
		SourceSnippets: []SourceSnippet{{FilePath: path, StartLine: text.StartLine, EndLine: text.EndLine, Content: truncate(text.ContextText, maxContextRunes)}},
	}
	result.BindRule(current)
	return result
}

// applyBinding records source identity without claiming that its graph path was proven.
func applyBinding(finding *Finding, resolution codeanchor.Resolution, binding *codeanchor.Binding) {
	finding.CandidateNodeIDs = resolution.CandidateIDs()
	finding.EvidenceStatus = resolution.Status
	if binding != nil {
		finding.LocationSource, finding.MatchedNodeID = binding.LocationSource, binding.MatchedNodeID
		finding.TraversalNodeID, finding.CarrierNodeID = binding.TraversalNodeID, binding.CarrierNodeID
		finding.AnchorRole = string(binding.Role)
		finding.EvidenceStatus = binding.EvidenceStatus
		appendGapCodes(finding, binding.GapCodes)
	}
	if finding.EvidenceStatus == "" || finding.EvidenceStatus == toolscontract.FlowPathCandidate {
		finding.EvidenceStatus = resolution.Status
	}
	appendGapCodes(finding, resolution.GapCodes)
}

// appendGapCodes retains distinct binding diagnostics alongside structured flow gaps.
func appendGapCodes(finding *Finding, codes []string) {
	seen := make(map[string]bool, len(finding.GraphGaps))
	for _, gap := range finding.GraphGaps {
		seen[gap.Code] = true
	}
	for _, code := range codes {
		if code != "" && !seen[code] {
			finding.GraphGaps = append(finding.GraphGaps, toolscontract.Gap{Code: code})
			seen[code] = true
		}
	}
}

// truncate bounds display content without splitting UTF-8 runes.
func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + truncatedSuffix
}
