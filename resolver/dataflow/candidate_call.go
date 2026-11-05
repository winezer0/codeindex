package dataflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// CandidateCallProjection contains read-only argument and return alternatives for one real callable.
type CandidateCallProjection struct {
	Edges     []*basetypes.Edge
	ReadEdges int
}

// ProjectCandidateCall reuses the materializer's parameter rules without mutating persisted facts.
func ProjectCandidateCall(ctx context.Context, graph graph_store.ContextGraphReader, call *basetypes.Edge, candidate string) (result CandidateCallProjection, err error) {
	if graph == nil || call == nil || call.Kind != basetypes.EdgeCalls || call.Meta[basetypes.MetaCallableParameterCandidate] != true {
		return result, nil
	}
	allowed, err := candidateCallRecorded(call, candidate)
	if err != nil || !allowed {
		return result, err
	}
	reads := &candidateCallReader{ContextGraphReader: graph}
	graph = reads
	defer func() { result.ReadEdges = reads.readEdges }()
	owner, err := graph_store.ReadNodeStrict(ctx, graph, call.From)
	if err != nil {
		return result, err
	}
	target, err := graph_store.ReadNodeStrict(ctx, graph, candidate)
	if err != nil {
		return result, err
	}
	if owner == nil || target == nil || owner.ScopeID == "" || owner.ScopeID != target.ScopeID || owner.Language != target.Language ||
		(target.Kind != basetypes.KindFunction && target.Kind != basetypes.KindClosure) {
		return result, nil
	}
	arguments, err := graph_store.ReadInEdgesStrict(ctx, graph, call.To)
	if err != nil {
		return result, err
	}
	returns, err := graph_store.ReadOutEdgesStrict(ctx, graph, call.From)
	if err != nil {
		return result, err
	}
	for _, edge := range arguments {
		if edge.Kind != basetypes.EdgeArgOf || !sameCandidateCall(call, edge) {
			continue
		}
		projected := candidateFlowEdge(edge, call, candidate)
		projected.To = candidate
		position, ok := argPositionFromMeta(projected.Meta)
		if !ok {
			continue
		}
		var parameter string
		if name, _ := projected.Meta[basetypes.MetaArgumentName].(string); name != "" {
			parameter, err = paramNodeByKeyword(ctx, graph, candidate, name)
		} else {
			parameter, err = positionalArgumentTarget(ctx, graph, projected, position)
		}
		if err != nil {
			return result, err
		}
		if parameter != "" {
			projected.To = parameter
			result.Edges = append(result.Edges, projected)
		}
	}
	for _, edge := range returns {
		if edge.Kind == basetypes.EdgeReturnsTo && sameCandidateCall(call, edge) {
			projected := candidateFlowEdge(edge, call, candidate)
			projected.From = candidate
			result.Edges = append(result.Edges, projected)
		}
	}
	if call.MetaReturnUsage() == basetypes.ReturnUsageReturned {
		projected := candidateFlowEdge(call, call, candidate)
		projected.Kind, projected.From, projected.To = basetypes.EdgeReturnsTo, candidate, call.From
		projected.Meta[basetypes.MetaCallerCallable] = call.From
		projected.Meta[basetypes.MetaReturnPosition] = 0
		projected.Meta[basetypes.MetaReturnsToCall] = true
		result.Edges = append(result.Edges, projected)
	}
	return result, nil
}

// candidateCallRecorded requires an explicit source occurrence and a retained target identity.
func candidateCallRecorded(call *basetypes.Edge, candidate string) (bool, error) {
	callSite, _ := call.Meta[basetypes.MetaCallSiteID].(string)
	if call.SourceFile == "" || call.Line <= 0 || call.SourceCol <= 0 || callSite == "" {
		return false, nil
	}
	evidence, err := basetypes.DecodeCandidateEvidence(call.Meta[basetypes.MetaCandidateEvidence])
	if err != nil {
		return false, err
	}
	for _, item := range evidence {
		if item.CandidateID == candidate {
			return true, nil
		}
	}
	return false, nil
}

type candidateCallReader struct {
	graph_store.ContextGraphReader
	readEdges int
}

// GetInEdgesContext accounts for every native binding read, including parameter selection.
func (r *candidateCallReader) GetInEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	edges, err := graph_store.ReadInEdgesStrict(ctx, r.ContextGraphReader, id)
	r.readEdges += len(edges)
	return edges, err
}

// GetOutEdgesContext accounts for source occurrences consulted by the shared materializer.
func (r *candidateCallReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	edges, err := graph_store.ReadOutEdgesStrict(ctx, r.ContextGraphReader, id)
	r.readEdges += len(edges)
	return edges, err
}

// sameCandidateCall requires the exact source occurrence and explicit caller identity.
func sameCandidateCall(call, edge *basetypes.Edge) bool {
	caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	callSite, _ := call.Meta[basetypes.MetaCallSiteID].(string)
	edgeSite, _ := edge.Meta[basetypes.MetaCallSiteID].(string)
	return caller == call.From && callSite != "" && callSite == edgeSite &&
		call.SourceCol > 0 && call.SourceFile == edge.SourceFile && call.Line == edge.Line && call.SourceCol == edge.SourceCol &&
		call.Meta[basetypes.MetaOccurrenceID] == edge.Meta[basetypes.MetaOccurrenceID]
}

// candidateFlowEdge detaches evidence and marks the temporary context as a potential alternative.
func candidateFlowEdge(edge, call *basetypes.Edge, candidate string) *basetypes.Edge {
	projected := graph_store.CloneEdge(edge)
	if projected.Meta == nil {
		projected.Meta = make(map[string]any)
	}
	projected.Meta[basetypes.MetaCalleeTarget] = candidate
	projected.Meta[basetypes.MetaQueryCandidateBranch] = true
	projected.Meta[basetypes.MetaQueryCallbackContext] = true
	projected.Meta[basetypes.MetaCallableParameterCandidate] = true
	projected.Origin = call.Origin
	projected.ResolutionState = basetypes.ResolutionUnresolved
	return projected
}
