package finding

import (
	"fmt"

	"github.com/winezer0/codeindex/ruleengine/graphmatch"
	"github.com/winezer0/codeindex/ruleengine/pathmatch"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const (
	pairMessage       = "%s%s -> %s (%d hops)"
	exploreMessage    = "explore %s from %s (%d hops)"
	taintPrefix       = "taint: "
	backwardDirection = "backward"
)

// Endpoint associates native graph identity with an optional original text occurrence.
type Endpoint struct {
	Node     *toolscontract.NodeInfo
	Template *Finding
}

// Projection retains the original contexts of one already materialized candidate.
type Projection struct {
	Rule      *rule.Rule
	Candidate pathmatch.Candidate
	Source    Endpoint
	Sink      Endpoint
}

// Project converts detached native evidence without reading or traversing the graph again.
func Project(request Projection) *Finding {
	candidate := request.Candidate
	lookup := make(map[string]*toolscontract.NodeInfo, len(candidate.Nodes))
	for id, node := range candidate.Nodes {
		lookup[id] = cloneNode(node)
	}
	result := Clone(request.Source.Template)
	if result == nil {
		result = Clone(request.Sink.Template)
	}
	if result == nil {
		result = &Finding{}
	}
	result.BindRule(request.Rule)
	result.Path = nil
	for _, edge := range candidate.Path.Edges {
		value := toolscontract.CloneEdgeInfo(edge)
		result.Path = append(result.Path, PathHop{From: lookup[value.From], Edge: &value, To: lookup[value.To]})
	}
	result.RootID = candidate.RootID
	result.SourcePatterns = append([]string(nil), request.Rule.Sources...)
	result.Confidence = candidate.Annotation.Confidence
	result.ResolutionState = basetypes.QueryResolutionState(candidate.Annotation.ResolutionState)
	result.MinOrigin = candidate.Annotation.MinOrigin
	result.Gadgets = append([]string(nil), candidate.Annotation.Gadgets...)
	result.EvidenceStatus = candidate.Path.Classification
	result.GraphGaps = cloneGaps(candidate.Gaps)
	if candidate.SourceIndex >= 0 && candidate.SinkIndex >= 0 {
		result.Subject, result.Target = endpointNode(request.Source.Node, lookup), endpointNode(request.Sink.Node, lookup)
		result.QueryShape, result.SourceProven = QueryShapePair, true
		if result.EvidenceStatus == "" {
			result.EvidenceStatus = toolscontract.FlowPathCandidate
		}
		prefix := ""
		if request.Rule.GetMode() == rule.ModeTF {
			prefix = taintPrefix
		}
		result.Message = fmt.Sprintf(pairMessage, prefix, nodeName(result.Subject), nodeName(result.Target), len(result.Path))
		return result
	}
	root, direction := request.Sink, backwardDirection
	result.QueryShape = QueryShapeSinkOnly
	if candidate.SourceIndex >= 0 {
		root, direction, result.QueryShape = request.Source, string(toolscontract.FlowDirectionForward), QueryShapeSourceOnly
	}
	result.SourceProven = false
	result.Subject, result.Target = cloneNode(root.Node), cloneNode(root.Node)
	if len(result.Path) > 0 {
		result.Subject, result.Target = result.Path[0].From, result.Path[len(result.Path)-1].To
	}
	if result.EvidenceStatus == "" {
		result.EvidenceStatus = toolscontract.FlowPathExecutionOnly
		if len(result.Path) == 0 {
			result.EvidenceStatus = toolscontract.FlowPathCandidate
		}
	}
	result.Message = fmt.Sprintf(exploreMessage, direction, nodeDisplayName(root.Node), len(result.Path))
	return result
}

// FromNode projects every materialized NODE context using its original endpoint indexes.
func FromNode(current *rule.Rule, execution graphmatch.Execution) []*Finding {
	var result []*Finding
	for _, candidate := range execution.Candidates.Items {
		request := Projection{Rule: current, Candidate: candidate}
		if candidate.SourceIndex >= 0 && candidate.SourceIndex < len(execution.Prepared.Sources) {
			request.Source.Node = execution.Prepared.Sources[candidate.SourceIndex].Node
		}
		if candidate.SinkIndex >= 0 && candidate.SinkIndex < len(execution.Prepared.Sinks) {
			request.Sink.Node = execution.Prepared.Sinks[candidate.SinkIndex].Node
		}
		result = append(result, Project(request))
	}
	return result
}

// endpointNode prefers the detached materialized node over a preparation fallback.
func endpointNode(node *toolscontract.NodeInfo, lookup map[string]*toolscontract.NodeInfo) *toolscontract.NodeInfo {
	if node != nil && lookup[node.ID] != nil {
		return lookup[node.ID]
	}
	return cloneNode(node)
}

// nodeName preserves an unknown endpoint rather than inventing a symbol.
func nodeName(node *toolscontract.NodeInfo) string {
	if node == nil {
		return ""
	}
	return node.Name
}

// nodeDisplayName uses the most specific available display identity.
func nodeDisplayName(node *toolscontract.NodeInfo) string {
	if node == nil {
		return ""
	}
	if node.QualName != "" {
		return node.QualName
	}
	return node.Name
}

// cloneNode detaches mutable query metadata at the public result boundary.
func cloneNode(node *toolscontract.NodeInfo) *toolscontract.NodeInfo {
	if node == nil {
		return nil
	}
	value := toolscontract.CloneNodeInfo(*node)
	return &value
}

// cloneGaps reuses the canonical deep-copy policy for native flow diagnostics.
func cloneGaps(gaps []toolscontract.Gap) []toolscontract.Gap {
	if gaps == nil {
		return nil
	}
	result := make([]toolscontract.Gap, len(gaps))
	for index, gap := range gaps {
		result[index] = toolscontract.CloneFlowGap(gap)
	}
	return result
}

// Clone detaches all mutable evidence carried by a finding.
func Clone(input *Finding) *Finding {
	if input == nil {
		return nil
	}
	value := *input
	value.Subject, value.Target = cloneNode(input.Subject), cloneNode(input.Target)
	value.Path = make([]PathHop, len(input.Path))
	for index, hop := range input.Path {
		value.Path[index] = PathHop{From: cloneNode(hop.From), To: cloneNode(hop.To)}
		if hop.Edge != nil {
			edge := toolscontract.CloneEdgeInfo(*hop.Edge)
			value.Path[index].Edge = &edge
		}
	}
	value.SourcePatterns = append([]string(nil), input.SourcePatterns...)
	value.SourceSnippets = append([]SourceSnippet(nil), input.SourceSnippets...)
	value.Gadgets = append([]string(nil), input.Gadgets...)
	value.CandidateNodeIDs = append([]string(nil), input.CandidateNodeIDs...)
	value.GraphGaps = cloneGaps(input.GraphGaps)
	return &value
}
