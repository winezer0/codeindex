package toolscontract

import (
	"slices"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// CloneNodeInfo detaches native node metadata, arity and nested access grants.
func CloneNodeInfo(value NodeInfo) NodeInfo {
	value.Meta = graphcopy.CloneMeta(value.Meta)
	value.ArgCount = cloneFlowPointer(value.ArgCount)
	if value.ArgCount != nil {
		value.ArgCount.Max = cloneFlowPointer(value.ArgCount.Max)
	}
	value.AccessScopes = slices.Clone(value.AccessScopes)
	for index := range value.AccessScopes {
		value.AccessScopes[index].Grants = slices.Clone(value.AccessScopes[index].Grants)
	}
	return value
}

// CloneGraphPath detaches every mutable field while preserving metadata types.
func CloneGraphPath(value GraphPath) GraphPath {
	value.NodeIDs = slices.Clone(value.NodeIDs)
	value.Explanations = slices.Clone(value.Explanations)
	value.Edges = cloneFlowEdges(value.Edges)
	value.LowerBound = cloneFlowPointer(value.LowerBound)
	return value
}

// CloneFlowPair detaches the identifiers associated with one source-target pair.
func CloneFlowPair(value FlowPairResult) FlowPairResult {
	value.PathIDs = slices.Clone(value.PathIDs)
	value.GapIDs = slices.Clone(value.GapIDs)
	value.BoundaryIDs = slices.Clone(value.BoundaryIDs)
	return value
}

// ClonePotentialPath detaches candidate evidence without promoting its authority.
func ClonePotentialPath(value PotentialPath) PotentialPath {
	value.PrefixNodes = slices.Clone(value.PrefixNodes)
	value.PrefixEdges = cloneFlowEdges(value.PrefixEdges)
	value.BoundaryEdge = cloneFlowBoundary(value.BoundaryEdge)
	value.CandidateEvidence = cloneFlowCandidates(value.CandidateEvidence)
	return value
}

// CloneFlowGap detaches diagnostics, boundaries, and candidate provenance.
func CloneFlowGap(value Gap) Gap {
	value.Diagnostic = cloneFlowPointer(value.Diagnostic)
	value.PrefixNodeIDs = slices.Clone(value.PrefixNodeIDs)
	value.Vias = slices.Clone(value.Vias)
	value.EvidenceEdges = cloneFlowEdges(value.EvidenceEdges)
	value.CandidateNodeIDs = slices.Clone(value.CandidateNodeIDs)
	value.CandidateEvidence = cloneFlowCandidates(value.CandidateEvidence)
	value.BoundaryEdge = cloneFlowBoundary(value.BoundaryEdge)
	value.LowerBound = cloneFlowPointer(value.LowerBound)
	return value
}

// CloneEdgeInfo detaches mutable parser metadata and nested candidate supports.
func CloneEdgeInfo(value EdgeInfo) EdgeInfo {
	value.Meta = graphcopy.CloneMeta(value.Meta)
	value.UnresolvedTarget = value.UnresolvedTarget.Clone()
	value.Vias = slices.Clone(value.Vias)
	value.CandidateNodeIDs = slices.Clone(value.CandidateNodeIDs)
	value.CandidateEvidence = cloneFlowCandidates(value.CandidateEvidence)
	return value
}

// cloneFlowEdges preserves parser-owned metadata values across detached results.
func cloneFlowEdges(values []EdgeInfo) []EdgeInfo {
	result := slices.Clone(values)
	for index := range result {
		result[index] = CloneEdgeInfo(values[index])
	}
	return result
}

// cloneFlowBoundary handles optional boundary edges without losing metadata types.
func cloneFlowBoundary(value *EdgeInfo) *EdgeInfo {
	if value == nil {
		return nil
	}
	result := CloneEdgeInfo(*value)
	return &result
}

// cloneFlowCandidates detaches nested candidate supports.
func cloneFlowCandidates(values []basetypes.CandidateEvidence) []basetypes.CandidateEvidence {
	result := slices.Clone(values)
	for index := range result {
		result[index].Supports = slices.Clone(values[index].Supports)
	}
	return result
}

// cloneFlowPointer detaches optional scalar and diagnostic values.
func cloneFlowPointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	result := *value
	return &result
}
