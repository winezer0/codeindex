package flowhttp

import (
	"context"
	"path/filepath"
	"sort"

	nativeanchor "github.com/winezer0/codeindex/ruleengine/codeanchor"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

const anchorCallContextIncomplete = "anchor_call_context_incomplete"

// callTargetRequest groups bounded native call context and HTTP selection constraints.
type callTargetRequest struct {
	location   codeFlowLocation
	anchors    []nativeanchor.Candidate
	candidates []flowAnchorCandidate
	nodeKinds  []string
	cache      map[string]toolscontract.GraphContextResult
}

type callTargetResult struct {
	candidates []flowAnchorCandidate
	incomplete bool
}

type callTargetOccurrence struct {
	ownerID  string
	location codeFlowLocation
}

// appendCallTargetCandidates retains native call-site evidence and never hides failed context reads.
func appendCallTargetCandidates(ctx context.Context, service *codequery.Service, request callTargetRequest) (callTargetResult, error) {
	result := callTargetResult{candidates: request.candidates}
	allowed := make(map[string]bool, len(request.nodeKinds))
	for _, kind := range request.nodeKinds {
		allowed[kind] = true
	}
	seen := make(map[string]bool, len(result.candidates))
	for _, candidate := range result.candidates {
		seen[candidate.Node.ID] = true
	}
	for _, anchor := range request.anchors {
		owner := anchor.CallableNode
		if owner == nil || owner.ID == "" {
			continue
		}
		graph, cached := request.cache[owner.ID]
		if !cached {
			var err error
			graph, err = service.QueryGraphContext(ctx, toolscontract.GraphContextRequest{
				RootID: owner.ID, Direction: toolscontract.GraphContextForward, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls},
				Budget: toolscontract.FlowQueryBudget{MaxDepth: 1, MaxNodes: 1000, MaxEdges: 1000},
			})
			if err != nil {
				return result, err
			}
			request.cache[owner.ID] = graph
		}
		result.incomplete = result.incomplete || graph.Truncation.Truncated
		result.candidates = appendCallContextCandidates(graph, callTargetOccurrence{ownerID: owner.ID, location: request.location}, result.candidates, seen, allowed)
	}
	sort.SliceStable(result.candidates, func(i, j int) bool { return anchorCandidateLess(result.candidates[i], result.candidates[j]) })
	return result, nil
}

// appendCallContextCandidates projects only call targets supported by the matched source occurrence.
func appendCallContextCandidates(graph toolscontract.GraphContextResult, occurrence callTargetOccurrence, candidates []flowAnchorCandidate, seen, allowed map[string]bool) []flowAnchorCandidate {
	location := occurrence.location
	nodes := make(map[string]toolscontract.NodeInfo, len(graph.Nodes))
	for _, node := range graph.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range graph.Edges {
		if edge.From != occurrence.ownerID || edge.Kind != basetypes.EdgeCalls || edge.Line != location.StartLine || filepath.ToSlash(edge.SourceFile) != filepath.ToSlash(location.FilePath) {
			continue
		}
		if edge.SourceCol > 0 && location.StartCol > 0 && (edge.SourceCol > location.EndCol || edge.SourceCol < location.StartCol-32) {
			continue
		}
		node, exists := nodes[edge.To]
		if !exists || seen[node.ID] || len(allowed) > 0 && !allowed[string(node.Kind)] {
			continue
		}
		display := graphview.PresentNode(node)
		if !anchorNodeQueryable(display) {
			continue
		}
		seen[node.ID] = true
		candidates = append(candidates, flowAnchorCandidate{Node: display, Kind: anchorKindCallTarget, Queryable: true, Recommended: true, Reason: anchorKindCallTarget})
	}
	return candidates
}
