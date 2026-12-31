package flowhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
)

const sourceSinkMaxPaths = 100

type sourceSinkPathView struct {
	PathRef     *toolscontract.ShortReference `json:"path_ref,omitempty"`
	SourceID    string                        `json:"source_id"`
	SinkID      string                        `json:"sink_id"`
	NodeIDs     []string                      `json:"node_ids"`
	EdgeIndexes []int                         `json:"edge_indexes"`
}

type sourceSinkGraphResponse struct {
	NodeRefs    map[string]toolscontract.ShortReference `json:"node_refs,omitempty"`
	Nodes       []*graphview.Node                       `json:"nodes"`
	Edges       []*graphview.Edge                       `json:"edges"`
	SourceIDs   []string                                `json:"source_ids"`
	SinkIDs     []string                                `json:"sink_ids"`
	Paths       []sourceSinkPathView                    `json:"paths"`
	PathCount   int                                     `json:"path_count"`
	Unreachable bool                                    `json:"unreachable"`
	Truncation  toolscontract.QueryTruncation           `json:"truncation"`
}

func requestIDList(r *http.Request, key string) []string {
	return normalizeIDs(r.URL.Query()[key])
}

// sourceSinkGraph supports multiple Sources, Sinks, or either endpoint.
// The underlying path queries remain the same as the existing flow search.
func (s *handler) sourceSinkGraph(w http.ResponseWriter, r *http.Request) {
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	r = r.WithContext(queryContext)
	sourceIDs := requestIDList(r, "source_ids")
	sinkIDs := requestIDList(r, "sink_ids")
	if len(sourceIDs) == 0 && len(sinkIDs) == 0 {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New("source_ids or sink_ids is required"))
		return
	}
	if !httpapi.RequireQueries(w, s.state.Ready()) {
		return
	}
	pinned, release, err := s.state.PinProjectQueries(r.Context())
	if err != nil {
		httpapi.WriteError(w, http.StatusConflict, err)
		return
	}
	defer release()
	r = r.WithContext(pinned)
	sources, err := resolveFlowNodes(r, s.state, sourceIDs)
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, err)
		return
	}
	sinks, err := resolveFlowNodes(r, s.state, sinkIDs)
	if err != nil {
		httpapi.WriteError(w, http.StatusNotFound, err)
		return
	}
	nodeKinds := httpapi.SelectedGraphKinds(r, "node_kinds")
	for _, node := range append(append([]*graphview.Node{}, sources...), sinks...) {
		if !graphview.MatchesScope(node, httpapi.Scope(r)) || !graphview.MatchesPackage(node, httpapi.Split(r, "package")) {
			httpapi.WriteError(w, http.StatusNotFound, toolscontract.ErrNodeNotFound)
			return
		}
		if node != nil && !graphview.NodeKindSelected(node, nodeKinds) {
			httpapi.WriteError(w, http.StatusBadRequest, errors.New("selected endpoint is excluded by node type filters"))
			return
		}
	}
	edgeKinds := httpapi.SelectedGraphKinds(r, "edge_kinds")
	if !httpapi.HasQuery(r, "edge_kinds") {
		edgeKinds = nil
	}
	includeUNRS := true
	if httpapi.HasQuery(r, "include_unrs") {
		includeUNRS = httpapi.QueryBool(r, "include_unrs")
	}
	budget := newFlowPathBudget(sourceSinkMaxPaths)
	result := sourceSinkGraphResponse{SourceIDs: sourceIDs, SinkIDs: sinkIDs, Paths: make([]sourceSinkPathView, 0)}
	nodeByID := make(map[string]*graphview.Node)
	orderedNodes := make([]*graphview.Node, 0)
	orderedEdges := make([]*graphview.Relation, 0)
	edgeIndexes := make(map[string]int)
	displayedPaths := make([]flowPath, 0)
	for _, node := range sources {
		appendSourceSinkNode(nodeByID, &orderedNodes, node)
	}
	for _, node := range sinks {
		appendSourceSinkNode(nodeByID, &orderedNodes, node)
	}

	consume := func(paths []flowPath, sourceID, sinkID string) {
		for _, path := range paths {
			if budget.exhausted() {
				return
			}
			if !sourceSinkPathAllowed(path, nodeKinds, includeUNRS) {
				continue
			}
			budget.reserve(1)
			pathSource, pathSink := sourceID, sinkID
			if pathSource == "" && len(path.Nodes) > 0 {
				pathSource = path.Nodes[0].ID
			}
			if pathSink == "" && len(path.Nodes) > 0 {
				pathSink = path.Nodes[len(path.Nodes)-1].ID
			}
			result.Paths = append(result.Paths, addSourceSinkPath(&orderedNodes, nodeByID, &orderedEdges, edgeIndexes, path, pathSource, pathSink, includeUNRS))
			displayedPaths = append(displayedPaths, path)
		}
	}
	if len(sources) > 0 && len(sinks) > 0 {
		resolvedSourceIDs := make([]string, 0, len(sources))
		for _, source := range sources {
			resolvedSourceIDs = append(resolvedSourceIDs, source.ID)
		}
		resolvedSinkIDs := make([]string, 0, len(sinks))
		for _, sink := range sinks {
			resolvedSinkIDs = append(resolvedSinkIDs, sink.ID)
		}
		pathRequest := newPairPathRequest(r, resolvedSourceIDs, resolvedSinkIDs, basetypes.FlowGraph, sourceSinkTraversalKinds(edgeKinds), flowDepth(r), budget.remaining(), flowConfidenceFilter{})
		pathsResult, pathErr := queryFlowPair(r.Context(), s.state, pathRequest)
		if pathErr != nil {
			httpapi.WriteError(w, http.StatusBadRequest, pathErr)
			return
		}
		result.Truncation = pathsResult.Evidence.Truncation
		for _, path := range flowPathsFromEvidence(pathsResult.Evidence, "forward", budget.remaining()) {
			consume([]flowPath{path}, path.SourceID, path.TargetID)
		}
	} else if len(sources) > 0 {
		flow, flowErr := traverseFlowRootsWithKinds(r, s.state, sources, "forward", string(basetypes.FlowGraph), sourceSinkTraversalKinds(edgeKinds), 0, budget.remaining(), flowConfidenceFilter{})
		if flowErr != nil && !errors.Is(flowErr, toolscontract.ErrNodeNotFound) {
			httpapi.WriteError(w, http.StatusBadRequest, flowErr)
			return
		}
		result.Truncation = flow.Truncation
		for _, path := range flow.Paths {
			consume([]flowPath{path}, path.SourceID, "")
		}
	} else {
		flow, flowErr := traverseFlowRootsWithKinds(r, s.state, sinks, "backward", string(basetypes.FlowGraph), sourceSinkTraversalKinds(edgeKinds), 0, budget.remaining(), flowConfidenceFilter{})
		if flowErr != nil && !errors.Is(flowErr, toolscontract.ErrNodeNotFound) {
			httpapi.WriteError(w, http.StatusBadRequest, flowErr)
			return
		}
		result.Truncation = flow.Truncation
		for _, path := range flow.Paths {
			consume([]flowPath{path}, "", path.TargetID)
		}
	}
	result.PathCount = budget.used
	result.Unreachable = result.PathCount == 0
	result.Nodes = orderedNodes
	result.Edges = graphview.ProjectEdges(orderedEdges)
	if !s.attachFlowReferences(w, r, &result.NodeRefs, result.Nodes, displayedPaths) {
		return
	}
	for i := range displayedPaths {
		result.Paths[i].PathRef = displayedPaths[i].PathRef
	}
	httpapi.WriteJSON(w, http.StatusOK, result)
}

// sourceSinkTraversalKinds limits endpoint searches to execution and data-flow edges.
func sourceSinkTraversalKinds(selected []string) []string {
	flowKinds := basetypes.FlowKinds(basetypes.FlowGraph)
	if len(selected) == 0 {
		return basetypes.EdgeKindStrings(flowKinds)
	}
	allowed := make(map[string]struct{}, len(flowKinds))
	for _, kind := range flowKinds {
		allowed[string(kind)] = struct{}{}
	}
	result := make([]string, 0, len(selected))
	seen := make(map[string]struct{}, len(selected))
	for _, kind := range selected {
		kind = strings.ToLower(strings.TrimSpace(kind))
		if _, ok := allowed[kind]; !ok {
			continue
		}
		if _, ok := seen[kind]; ok {
			continue
		}
		seen[kind] = struct{}{}
		result = append(result, kind)
	}
	if len(result) == 0 {
		return []string{httpapi.GraphNoKind}
	}
	return result
}

func sourceSinkPathAllowed(path flowPath, nodeKinds []string, includeUNRS bool) bool {
	for _, node := range path.Nodes {
		if !graphview.NodeKindSelected(node, nodeKinds) {
			return false
		}
	}
	for _, edge := range path.Edges {
		if !includeUNRS && basetypes.IsUnresolvedTarget(edge.To) {
			return false
		}
	}
	return true
}

func appendSourceSinkNode(byID map[string]*graphview.Node, ordered *[]*graphview.Node, node *graphview.Node) {
	if node == nil || byID[node.ID] != nil {
		return
	}
	byID[node.ID] = node
	*ordered = append(*ordered, node)
}

func addSourceSinkPath(orderedNodes *[]*graphview.Node, nodeByID map[string]*graphview.Node, orderedEdges *[]*graphview.Relation, edgeIndexes map[string]int, path flowPath, sourceID, sinkID string, includeUNRS bool) sourceSinkPathView {
	nodeIDs := make([]string, 0, len(path.Nodes)+1)
	for _, node := range path.Nodes {
		if node != nil {
			appendSourceSinkNode(nodeByID, orderedNodes, node)
			nodeIDs = appendUniqueID(nodeIDs, node.ID)
		}
	}
	pathEdgeIndexes := make([]int, 0, len(path.Edges))
	for _, edge := range path.Edges {
		if edge == nil || (!includeUNRS && basetypes.IsUnresolvedTarget(edge.To)) {
			continue
		}
		if basetypes.IsUnresolvedTarget(edge.To) {
			appendSourceSinkNode(nodeByID, orderedNodes, graphview.UnresolvedBoundaryNode(edge))
		}
		nodeIDs = appendUniqueID(nodeIDs, edge.From)
		nodeIDs = appendUniqueID(nodeIDs, edge.To)
		key := sourceSinkEdgeKey(edge)
		index, ok := edgeIndexes[key]
		if !ok {
			index = len(*orderedEdges)
			edgeIndexes[key] = index
			*orderedEdges = append(*orderedEdges, edge)
		}
		pathEdgeIndexes = append(pathEdgeIndexes, index)
	}
	return sourceSinkPathView{SourceID: sourceID, SinkID: sinkID, NodeIDs: nodeIDs, EdgeIndexes: pathEdgeIndexes}
}

func appendUniqueID(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func sourceSinkEdgeKey(edge *graphview.Relation) string {
	return strings.Join([]string{edge.From, edge.To, edge.Kind, edge.FilePath, strconv.Itoa(edge.Line), edge.Alias}, "\x00")
}
