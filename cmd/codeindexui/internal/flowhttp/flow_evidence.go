package flowhttp

import (
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

// flowEvidenceView retains native policy and diagnostics while exposing the fields used in HTTP rendering.
type flowEvidenceView struct {
	Native           toolscontract.FlowEvidence              `json:"-"`
	Nodes            []*graphview.Node                       `json:"nodes,omitempty"`
	Paths            []flowEvidencePath                      `json:"paths"`
	Gaps             []flowEvidenceGap                       `json:"gaps,omitempty"`
	Truncation       toolscontract.QueryTruncation           `json:"truncation"`
	Revision         string                                  `json:"revision"`
	SnapshotIdentity string                                  `json:"snapshot_identity,omitempty"`
	UpgradeStatuses  []enrichment.FullValueFlowUpgradeStatus `json:"upgrade_statuses,omitempty"`
}

type flowEvidencePath struct {
	ID             string                         `json:"id"`
	SourceID       string                         `json:"source_id"`
	TargetID       string                         `json:"target_id"`
	NodeIDs        []string                       `json:"node_ids"`
	Edges          []*graphview.Relation          `json:"edges"`
	Confidence     float64                        `json:"confidence,omitempty"`
	State          basetypes.QueryResolutionState `json:"state,omitempty"`
	Classification string                         `json:"classification,omitempty"`
}

type flowEvidenceGap struct {
	Nature            analysiscontract.DiagnosticNature `json:"nature,omitempty"`
	Diagnostic        *basetypes.StageDiagnostic        `json:"diagnostic,omitempty"`
	ID                string                            `json:"id"`
	Scope             string                            `json:"scope,omitempty"`
	BoundaryEdge      *graphview.Relation               `json:"boundary_edge,omitempty"`
	SourceID          string                            `json:"source_id,omitempty"`
	TargetID          string                            `json:"target_id,omitempty"`
	TargetNodeID      string                            `json:"target_node_id,omitempty"`
	Code              string                            `json:"code"`
	From              string                            `json:"from,omitempty"`
	To                string                            `json:"to,omitempty"`
	BreakpointNodeID  string                            `json:"breakpoint_node_id,omitempty"`
	PrefixNodeIDs     []string                          `json:"prefix_node_ids,omitempty"`
	Kind              string                            `json:"kind,omitempty"`
	Origin            string                            `json:"origin,omitempty"`
	Vias              []string                          `json:"vias,omitempty"`
	DispatchReason    string                            `json:"dispatch_reason,omitempty"`
	EvidenceEdges     []*graphview.Relation             `json:"evidence_edges,omitempty"`
	CandidateNodeIDs  []string                          `json:"candidate_node_ids,omitempty"`
	CandidateEvidence []basetypes.CandidateEvidence     `json:"candidate_evidence,omitempty"`
	Truncated         bool                              `json:"truncated,omitempty"`
	LowerBound        int                               `json:"lower_bound,omitempty"`
}

type flowPairView struct {
	SourceID    string                        `json:"source_id"`
	TargetID    string                        `json:"target_id"`
	State       toolscontract.FlowPairState   `json:"state"`
	PathIDs     []string                      `json:"path_ids,omitempty"`
	GapIDs      []string                      `json:"gap_ids,omitempty"`
	BoundaryIDs []string                      `json:"boundary_ids,omitempty"`
	Truncation  toolscontract.QueryTruncation `json:"truncation"`
}

type pairFlowView struct {
	Evidence flowEvidenceView `json:"evidence"`
	Pairs    []flowPairView   `json:"pairs"`
}

// neighborhoodFlowView keeps native root ownership alongside HTTP path views.
type neighborhoodFlowView struct {
	Evidence flowEvidenceView
	Roots    []toolscontract.FlowRootResult
}

// These response projections preserve the existing HTTP format during migration.
// Query ownership, traversal, completeness and expansion remain native CodeIndex responsibilities.
// presentNativePairFlow retains all native pair evidence even when execution also returns an error.
func presentNativePairFlow(input toolscontract.FlowPathResult) pairFlowView {
	result := pairFlowView{Evidence: presentNativeFlowEvidence(input.FlowEvidence)}
	for _, pair := range input.Pairs {
		converted := flowPairView{SourceID: pair.SourceID, TargetID: pair.TargetID, State: presentNativePairState(pair.State), PathIDs: append([]string(nil), pair.PathIDs...), GapIDs: append([]string(nil), pair.GapIDs...), BoundaryIDs: append([]string(nil), pair.BoundaryIDs...)}
		if converted.State == toolscontract.FlowPairIncomplete {
			converted.Truncation = result.Evidence.Truncation
		}
		result.Pairs = append(result.Pairs, converted)
	}
	return result
}

// presentNativeFlowEvidence maps the authoritative public projection without querying the graph again.
func presentNativeFlowEvidence(input toolscontract.FlowEvidence) flowEvidenceView {
	result := flowEvidenceView{
		Revision: input.AnalysisRevision.CacheKey(), SnapshotIdentity: input.SnapshotIdentity, Native: input,
		Truncation: toolscontract.QueryTruncation{Truncated: input.Truncated, Reasons: append([]string(nil), input.TruncationReasons...), ScannedNodes: input.ScannedNodes, ScannedEdges: input.ScannedEdges, Depth: input.TruncationDepth},
	}
	for _, node := range input.Nodes {
		result.Nodes = append(result.Nodes, graphview.FlowNode(node))
	}
	for _, path := range input.Paths {
		if len(path.NodeIDs) == 0 {
			continue
		}
		sourceID, targetID := path.NodeIDs[0], path.NodeIDs[len(path.NodeIDs)-1]
		convertedEdges := graphview.FlowEdges(path.Edges)
		id := path.ID
		result.Paths = append(result.Paths, flowEvidencePath{ID: id, SourceID: sourceID, TargetID: targetID, NodeIDs: append([]string(nil), path.NodeIDs...), Edges: convertedEdges, Confidence: path.Confidence, State: basetypes.QueryResolutionState(path.State), Classification: path.Classification})
	}

	for _, gap := range input.Gaps {
		sourceID := gap.From
		if len(gap.PrefixNodeIDs) > 0 {
			sourceID = gap.PrefixNodeIDs[0]
		}
		targetID := gap.To
		if gap.TargetNodeID != "" {
			targetID = gap.TargetNodeID
		}
		result.Gaps = append(result.Gaps, flowEvidenceGap{
			Nature: analysiscontract.NormalizeDiagnosticNature(gap.Nature, gap.Code, gap.Truncated),
			ID:     gap.ID, Scope: string(gap.Scope), BoundaryEdge: graphview.FlowEdge(gap.BoundaryEdge),
			SourceID: sourceID, TargetID: targetID, TargetNodeID: gap.TargetNodeID,
			Diagnostic: gap.Diagnostic, Code: gap.Code, From: gap.From, To: gap.To,
			BreakpointNodeID: gap.BreakpointNodeID, PrefixNodeIDs: append([]string(nil), gap.PrefixNodeIDs...),
			Kind: string(gap.Kind), Origin: gap.Origin, Vias: append([]string(nil), gap.Vias...),
			DispatchReason: gap.DispatchReason, EvidenceEdges: graphview.FlowEdges(gap.EvidenceEdges),
			CandidateNodeIDs:  append([]string(nil), gap.CandidateNodeIDs...),
			CandidateEvidence: append([]basetypes.CandidateEvidence(nil), gap.CandidateEvidence...),
			Truncated:         gap.Truncated, LowerBound: presentOptionalBound(gap.LowerBound),
		})
	}

	return result
}

func presentNativePairState(value toolscontract.FlowPairState) toolscontract.FlowPairState {
	switch value {
	case toolscontract.FlowPairFound:
		return toolscontract.FlowPairFound
	case toolscontract.FlowPairIncomplete:
		return toolscontract.FlowPairIncomplete
	case toolscontract.FlowPairSourceMissing:
		return toolscontract.FlowPairSourceMissing
	case toolscontract.FlowPairTargetMissing:
		return toolscontract.FlowPairTargetMissing
	case toolscontract.FlowPairFailed:
		return toolscontract.FlowPairFailed
	case toolscontract.FlowPairNotEvaluated:
		return toolscontract.FlowPairNotEvaluated
	case toolscontract.FlowPairNoPath:
		return toolscontract.FlowPairNoPath
	default:
		return toolscontract.FlowPairFailed
	}
}

func presentOptionalBound(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

// presentNativeNeighborhoodFlow preserves native evidence and explicit root outcomes without requerying.
func presentNativeNeighborhoodFlow(input toolscontract.FlowNeighborhoodResult) neighborhoodFlowView {
	result := neighborhoodFlowView{Evidence: presentNativeFlowEvidence(input.FlowEvidence)}
	result.Roots = append([]toolscontract.FlowRootResult(nil), input.Roots...)

	return result
}
