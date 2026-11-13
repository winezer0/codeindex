package valueflow

import (
	"context"
	"iter"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

const endpointNodeBatchSize = 1000

var overlayEdgeKinds = []basetypes.EdgeKind{basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo, basetypes.EdgeReads, basetypes.EdgeWrites}

// Collect preserves native node and edge metadata under one extraction snapshot.
func Collect(ctx context.Context, source graph_store.ContextReadSessionProvider, candidates []enrichment.FullValueFlowCandidate) (*graphquery.EnrichedFactSet, error) {
	if source == nil {
		return nil, graph_store.ErrContextReaderUnavailable
	}
	facts := &graphquery.EnrichedFactSet{Origin: graphquery.FactOriginEnriched, CandidateKey: enrichment.CandidateSetIdentity(candidates)}
	callers, files := candidateScope(candidates)
	err := source.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		seen := make(map[string]*basetypes.Edge)
		for _, kind := range overlayEdgeKinds {
			edges, err := graph_store.ReadEdgesByKindStrict(ctx, reader, kind)
			if err != nil {
				return err
			}
			collectEdges(edges, callers, files, seen, facts)
		}
		return collectNodes(ctx, reader, files, facts)
	})
	if err != nil {
		return nil, err
	}
	facts.GapCodes = enrichment.NormalizeGapCodes(facts.GapCodes)
	sort.Slice(facts.Edges, func(i, j int) bool {
		return basetypes.EdgeOverlayIdentity(facts.Edges[i]) < basetypes.EdgeOverlayIdentity(facts.Edges[j])
	})
	return graphquery.CloneEnrichedFactSet(facts), nil
}

// collectEdges retains producer identities and marks unscoped caller evidence as a candidate.
func collectEdges(edges iter.Seq[*basetypes.Edge], callers, files map[string]bool, seen map[string]*basetypes.Edge, facts *graphquery.EnrichedFactSet) {
	for edge := range edges {
		if edge == nil || edge.From == "" || edge.To == "" {
			continue
		}
		caller, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
		if included, code := edgeScope(edge, caller, callers, files); !included {
			if code != "" {
				facts.GapCodes = append(facts.GapCodes, code)
			}
			continue
		}
		copy := graphquery.CloneEnrichedFactSet(&graphquery.EnrichedFactSet{Edges: []*basetypes.Edge{edge}}).Edges[0]
		if len(callers) > 0 && caller == "" {
			if copy.Meta == nil {
				copy.Meta = make(map[string]any)
			}
			copy.Meta[basetypes.MetaCandidate], copy.Meta[basetypes.MetaCandidateStatus] = true, basetypes.CandidateStatusUnresolved
			facts.GapCodes = append(facts.GapCodes, graphquery.GapCallerMissing)
		}
		key := basetypes.EdgeOverlayIdentity(copy)
		if prior := seen[key]; prior != nil {
			basetypes.MergeDuplicateEdge(prior, copy)
			continue
		}
		seen[key] = copy
		facts.Edges = append(facts.Edges, copy)
	}
}

// candidateScope derives allowed files and stable callable identities from explicit selections.
func candidateScope(candidates []enrichment.FullValueFlowCandidate) (map[string]bool, map[string]bool) {
	callers, files := make(map[string]bool), make(map[string]bool)
	for _, candidate := range candidates {
		candidate.FilePath, candidate.FunctionID = strings.TrimSpace(candidate.FilePath), strings.TrimSpace(candidate.FunctionID)
		if candidate.FilePath != "" {
			files[basetypes.NormalizePhysicalPath(candidate.FilePath)] = true
		}
		if candidate.FunctionID == "" {
			continue
		}
		callers[candidate.FunctionID] = true
		if identity := callable.CallableIdentityFromID(candidate.FunctionID); identity != "" {
			callers[identity] = true
		}
		if node := basetypes.ToNodeFromID(candidate.FunctionID); node.QualName != "" {
			callers[node.QualName] = true
		}
	}
	return callers, files
}

// edgeScope distinguishes excluded facts from facts whose ownership cannot be established.
func edgeScope(edge *basetypes.Edge, caller string, callers, files map[string]bool) (bool, string) {
	if len(callers) == 0 && len(files) == 0 {
		return true, ""
	}
	if caller != "" && len(callers) > 0 {
		// A known different owner is outside the selection, not unresolved.
		return callers[caller] || callers[callable.CallableIdentityFromID(caller)], ""
	}
	if edge.SourceFile != "" && len(files) > 0 {
		return files[basetypes.NormalizePhysicalPath(edge.SourceFile)], ""
	}
	return false, graphquery.GapCandidateScopeUnresolved
}

// collectNodes retains endpoint identities and location diagnostics before closing extraction storage.
func collectNodes(ctx context.Context, reader graph_store.ContextReader, files map[string]bool, facts *graphquery.EnrichedFactSet) error {
	nodes := make(map[string]*basetypes.Node)
	ids := make(map[string]bool)
	for _, edge := range facts.Edges {
		ids[edge.From], ids[edge.To] = true, true
	}
	ordered := make([]string, 0, len(ids))
	for id := range ids {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	for start := 0; start < len(ordered); start += endpointNodeBatchSize {
		batch, err := reader.GetNodesByIDsContext(ctx, ordered[start:min(start+endpointNodeBatchSize, len(ordered))])
		if err != nil {
			return err
		}
		for id, node := range batch {
			if node != nil {
				nodes[id] = node
			}
		}
	}
	for file := range files {
		batch, err := reader.GetFileNodesContext(ctx, file)
		if err != nil {
			return err
		}
		retainLocationNodes(batch, nodes, facts)
	}
	ordered = ordered[:0]
	for id := range nodes {
		ordered = append(ordered, id)
	}
	sort.Strings(ordered)
	for _, id := range ordered {
		facts.Nodes = append(facts.Nodes, nodes[id])
	}
	return nil
}

// retainLocationNodes carries allocation and diagnostic facts that need not own a value-flow edge.
func retainLocationNodes(batch []*basetypes.Node, nodes map[string]*basetypes.Node, facts *graphquery.EnrichedFactSet) {
	for _, node := range batch {
		if node == nil {
			continue
		}
		gaps := basetypes.ValueFlowGapCodes(node)
		if node.Meta[basetypes.MetaValueFlowDiagnostics] == nil {
			facts.GapCodes = append(facts.GapCodes, gaps...)
		}
		if node.Meta[basetypes.MetaValueAccess] != nil || node.Meta[basetypes.MetaValueFlowDiagnostics] != nil || len(gaps) > 0 {
			nodes[node.ID] = node
		}
	}
}
