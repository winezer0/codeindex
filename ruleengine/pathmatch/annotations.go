package pathmatch

import (
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// AnnotationRequest selects only native path facts and declared Rule name filters.
type AnnotationRequest struct {
	Edges      []*toolscontract.EdgeInfo
	Nodes      map[string]*toolscontract.NodeInfo
	Sanitizers []string
	Gadgets    []string
}

// Annotation describes deterministic Rule path policy, never a vulnerability verdict.
type Annotation struct {
	Confidence      float64                        `json:"confidence"`
	Weakest         float64                        `json:"weakest"`
	EdgeCount       int                            `json:"edge_count"`
	MinOrigin       string                         `json:"min_origin,omitempty"`
	ResolutionState basetypes.QueryResolutionState `json:"resolution_state"`
	Sanitized       bool                           `json:"sanitized"`
	Gadgets         []string                       `json:"gadgets,omitempty"`
}

// AnnotatePath applies the single origin score and ordered sanitizer/gadget policy.
// Missing origins remain the weakest evidence even when stronger edges follow them.
func AnnotatePath(request AnnotationRequest) Annotation {
	result := Annotation{ResolutionState: basetypes.QueryStateResolved}
	seenGadgets := make(map[string]bool)
	for _, edge := range request.Edges {
		if edge == nil {
			continue
		}
		score := basetypes.OriginScore(edge.Origin)
		if result.EdgeCount == 0 || score < result.Confidence {
			result.Confidence, result.Weakest, result.MinOrigin = score, score, edge.Origin
		}
		result.EdgeCount++
		result.ResolutionState = pathState(result.ResolutionState, edge.ResolutionState)
		annotateNode(&result, request.Nodes[edge.From], request, seenGadgets)
		annotateNode(&result, request.Nodes[edge.To], request, seenGadgets)
	}
	return result
}

// pathState preserves potential-before-unresolved precedence across the complete path.
func pathState(current basetypes.QueryResolutionState, value string) basetypes.QueryResolutionState {
	if current == basetypes.QueryStatePotential || value == string(basetypes.QueryStatePotential) {
		return basetypes.QueryStatePotential
	}
	if current == basetypes.QueryStateUnresolved || value == string(basetypes.QueryStateUnresolved) {
		return basetypes.QueryStateUnresolved
	}
	return basetypes.QueryStateResolved
}

// annotateNode retains first-occurrence gadget ordering while testing both node spellings.
func annotateNode(result *Annotation, node *toolscontract.NodeInfo, request AnnotationRequest, seen map[string]bool) {
	if node == nil {
		return
	}
	result.Sanitized = result.Sanitized || matchesName(node, request.Sanitizers)
	if matchesName(node, request.Gadgets) && !seen[node.Name] {
		seen[node.Name] = true
		result.Gadgets = append(result.Gadgets, node.Name)
	}
}

// matchesName preserves the declared substring policy without inventing aliases.
func matchesName(node *toolscontract.NodeInfo, patterns []string) bool {
	for _, pattern := range patterns {
		if strings.Contains(node.QualName, pattern) || strings.Contains(node.Name, pattern) {
			return true
		}
	}
	return false
}
