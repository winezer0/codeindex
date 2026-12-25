package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// coverageRelations reconciles only indexed, unique asynchronous occurrences; evidence stays unchanged.
func (reader *chainFactReader) coverageRelations(ctx context.Context, path toolscontract.GraphPath, boundaries []bool) ([]chaindedup.Relation, error) {
	result := toolscontract.PathCoverageRelations(path)
	var view *traverse.GraphView
	outgoing := map[string][]*basetypes.Edge{}
	for i, edge := range path.Edges {
		if !boundaries[i] || edge.InvocationTransition() != chainfuncsflow.TransitionSpawn {
			continue
		}
		from, to := reader.nodes[edge.From], reader.nodes[edge.To]
		if from == nil || to == nil || from.ScopeID == "" || to.ScopeID == "" || !basetypes.IsCallableNodeKind(from.Kind) || !basetypes.IsCallableNodeKind(to.Kind) {
			continue
		}
		if view == nil {
			engine, err := traverse.NewEngine(ctx, reader.service.store)
			if err != nil {
				return nil, err
			}
			view = engine.View()
		}
		edges, found := outgoing[edge.From]
		if !found {
			var err error
			edges, err = view.OutgoingContext(ctx, edge.From, querypolicy.Policy{Profile: basetypes.FlowCall, AllowedKinds: []basetypes.EdgeKind{basetypes.EdgeCalls, basetypes.EdgeSpawns}, Projection: querypolicy.ProjectionDisabled, IncludePotentialCandidates: true})
			if err != nil {
				return nil, err
			}
			outgoing[edge.From] = edges
		}
		if key := provenAsyncCoverage(edge, edges, from); key != "" {
			result[i].Identity = key
		}
	}
	return result, nil
}

// provenAsyncCoverage requires the supplied evidence to exist in the indexed query view, including unknown metadata.
func provenAsyncCoverage(edge toolscontract.EdgeInfo, edges []*basetypes.Edge, owner *basetypes.Node) string {
	inputKey := edge.OccurrenceCoverageIdentity()
	if inputKey == "" {
		return ""
	}
	membership := false
	canonical := ""
	for _, raw := range edges {
		candidate := edgeInfo(raw)
		candidate.TraversalDirection = edge.TraversalDirection
		if candidate.From != edge.From || candidate.To != edge.To || candidate.SourceFile != edge.SourceFile || candidate.Line != edge.Line || candidate.SourceCol != edge.SourceCol {
			continue
		}
		if candidate.OccurrenceCoverageIdentity() == inputKey {
			membership = true
		}
		if candidate.Kind != basetypes.EdgeCalls || candidate.ResolutionState != string(basetypes.QueryStateResolved) || candidate.Candidate || candidate.Speculative ||
			candidate.Meta[basetypes.MetaQueryCallbackContext] == true || candidate.InvocationTransition() != chainfuncsflow.TransitionSpawn || !sameInvocationOccurrence(edge, candidate, owner) {
			continue
		}
		key := candidate.OccurrenceCoverageIdentity()
		if key == "" {
			continue
		}
		if canonical != "" && canonical != key {
			return ""
		}
		canonical = key
	}
	if !membership {
		return ""
	}
	return canonical
}

// sameInvocationOccurrence rejects conflicting explicit identities and requires an exact authoritative call span.
func sameInvocationOccurrence(input, call toolscontract.EdgeInfo, owner *basetypes.Node) bool {
	span, ok := basetypes.CallSourceSpanFromMeta(call.Meta)
	if !ok || span.StartLine != call.Line || span.StartCol != call.SourceCol || call.CallSiteID == "" || call.OccurrenceID == "" {
		return false
	}
	if owner == nil || !chainContains(owner, &basetypes.Node{ScopeID: owner.ScopeID, FilePath: call.SourceFile, StartLine: span.StartLine, StartCol: span.StartCol, EndLine: span.EndLine, EndCol: span.EndCol}) {
		return false
	}
	if input.CallSiteID != "" && input.CallSiteID != call.CallSiteID || input.OccurrenceID != "" && input.OccurrenceID != call.OccurrenceID || input.CallerCallable != "" && input.CallerCallable != input.From {
		return false
	}
	if _, present := input.Meta[basetypes.MetaCallSourceSpan]; present {
		other, valid := basetypes.CallSourceSpanFromMeta(input.Meta)
		if !valid || other != span {
			return false
		}
	}
	return true
}
