package graphquery

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// HydratePath expands one raw path into node metadata, edge hops, and source snippets.
func (h *PathHydrator) HydratePath(ctx context.Context, path Path) (VulnerabilityChain, error) {
	return h.hydratePath(ctx, path, nil, nil, nil)
}

// HydrateResult expands every path in a raw vulnerability result.
func (h *PathHydrator) HydrateResult(ctx context.Context, result RawVulnerabilityResult) ([]VulnerabilityChain, error) {
	sources := candidateIndex(result.Sources)
	targets := candidateIndex(result.Targets)
	chains := make([]VulnerabilityChain, 0, len(result.Paths))
	for _, path := range result.Paths {
		if err := contextError(ctx); err != nil {
			return nil, err
		}
		chain, err := h.hydratePath(ctx, path, sources, targets, result.Nodes)
		if err != nil {
			return nil, err
		}
		chains = append(chains, chain)
	}
	return chains, nil
}

// HydrateSeedResult expands a seed query result while retaining endpoint evidence.
func (h *PathHydrator) HydrateSeedResult(ctx context.Context, result SeedQueryResult) ([]VulnerabilityChain, error) {
	return h.HydrateResult(ctx, result.Raw())
}

// hydratePath hydrates one path and attaches optional endpoint evidence.
func (h *PathHydrator) hydratePath(ctx context.Context, path Path, sources, targets map[string]SeedCandidate, rawNodes map[string]*basetypes.Node) (VulnerabilityChain, error) {
	if h == nil {
		h = &PathHydrator{options: HydrateOptions{IncludeDefinitions: true, IncludeCallSites: true}}
	}
	chain := VulnerabilityChain{Path: clonePath(path), Confidence: path.Confidence}
	if chain.Confidence <= 0 {
		chain.Confidence = pathConfidence(path)
	}
	snapshots := make([]NodeSnapshot, len(path.Nodes))
	for index, nodeID := range path.Nodes {
		if err := contextError(ctx); err != nil {
			return VulnerabilityChain{}, err
		}
		snapshot, err := h.hydrateNode(ctx, nodeID, rawNodes)
		if err != nil {
			return VulnerabilityChain{}, err
		}
		snapshots[index] = snapshot
	}
	if len(snapshots) > 0 {
		chain.Source = makeEndpoint(snapshots[0], sources)
		chain.Sink = makeEndpoint(snapshots[len(snapshots)-1], targets)
	}
	chain.Hops = make([]ChainHop, 0, len(path.Edges))
	for index, edge := range path.Edges {
		if index+1 >= len(snapshots) {
			break
		}
		hop := ChainHop{From: snapshots[index], Edge: edge, To: snapshots[index+1]}
		if h.options.IncludeCallSites {
			snippet, err := h.hydrateCallSite(ctx, edge, snapshots[index])
			if err != nil {
				return VulnerabilityChain{}, err
			}
			hop.CallSite = snippet
		}
		chain.Hops = append(chain.Hops, hop)
	}
	return chain, nil
}

// hydrateNode resolves one graph ID or preserves its canonical unresolved metadata.
func (h *PathHydrator) hydrateNode(ctx context.Context, nodeID string, rawNodes map[string]*basetypes.Node) (NodeSnapshot, error) {
	if h != nil && h.reader != nil {
		if node := rawNodes[nodeID]; node != nil {
			return h.hydrateResolvedNode(ctx, node)
		}
		if h.contextReader != nil {
			node, err := h.contextReader.GetNodeContext(ctx, nodeID)
			if err != nil {
				return NodeSnapshot{}, err
			}
			if node != nil {
				return h.hydrateResolvedNode(ctx, node)
			}
		} else if node := h.reader.GetNode(nodeID); node != nil {
			return h.hydrateResolvedNode(ctx, node)
		}
	}
	if node := rawNodes[nodeID]; node != nil {
		return h.hydrateResolvedNode(ctx, node)
	}
	return snapshotUnresolvedNode(nodeID), nil
}

// hydrateResolvedNode snapshots one node and loads its optional definition source.
func (h *PathHydrator) hydrateResolvedNode(ctx context.Context, node *basetypes.Node) (NodeSnapshot, error) {
	snapshot := snapshotResolvedNode(node)
	if h.options.IncludeDefinitions {
		snippet, err := h.hydrateDefinition(ctx, node)
		if err != nil {
			return NodeSnapshot{}, err
		}
		snapshot.Definition = snippet
	}
	return snapshot, nil
}

// hydrateDefinition reads the definition span of one resolved node.
func (h *PathHydrator) hydrateDefinition(ctx context.Context, node *basetypes.Node) (*SourceSnippet, error) {
	if h.source == nil || !basetypes.HasSourceLocation(node) {
		return nil, nil
	}
	span := nodeSpan(node)
	return h.readSnippet(ctx, sourceFileForNode(node), span)
}

// hydrateCallSite reads the source location carried by one graph edge.
func (h *PathHydrator) hydrateCallSite(ctx context.Context, edge *basetypes.Edge, from NodeSnapshot) (*SourceSnippet, error) {
	if h.source == nil || edge == nil || edge.Line <= 0 {
		return nil, nil
	}
	filePath := basetypes.NormalizePhysicalPath(edge.SourceFile)
	if basetypes.IsSyntheticFilePath(filePath) {
		filePath = ""
	}
	if filePath == "" {
		filePath = from.FilePath
	}
	if filePath == "" {
		return nil, nil
	}
	file := SourceFile{RepoPrefix: from.RepoPrefix, ProjectID: from.ProjectID, Path: filePath}
	span := SourceSpan{FilePath: filePath, StartLine: edge.Line, EndLine: edge.Line}
	return h.readSnippet(ctx, file, span)
}

// readSnippet converts non-cancellation source failures into unavailable snippets.
func (h *PathHydrator) readSnippet(ctx context.Context, file SourceFile, span SourceSpan) (*SourceSnippet, error) {
	snippet, err := h.source.ReadSpan(ctx, file, span)
	if err == nil {
		return &snippet, nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	snippet.Available = false
	snippet.Error = err.Error()
	return &snippet, nil
}

// snapshotResolvedNode copies graph node metadata into a stable response value.
func snapshotResolvedNode(node *basetypes.Node) NodeSnapshot {
	normalized := *node
	basetypes.NormalizeNodeLocation(&normalized)
	node = &normalized
	snapshot := NodeSnapshot{
		ID: node.ID, Kind: node.Kind, Name: node.Name, QualName: node.QualName,
		PkgName: node.PkgName, TypeName: node.TypeName, FilePath: node.FilePath,
		StartLine: node.StartLine, StartCol: node.StartCol, EndLine: node.EndLine,
		EndCol: node.EndCol, Language: node.Language, Ecosys: node.Ecosys, Source: node.Source,
		RepoPrefix: node.RepoPrefix, WorkspaceID: node.WorkspaceID, ProjectID: node.ProjectID,
		ArgCount: cloneInt(node.ArgCount), Meta: cloneMeta(node.Meta), Resolved: true,
	}
	if node.Kind == basetypes.KindMethod {
		snapshot.Method = node.Name
	}
	return snapshot
}

// snapshotUnresolvedNode parses canonical unresolved target metadata without graph mutation.
func snapshotUnresolvedNode(nodeID string) NodeSnapshot {
	target := basetypes.ParseUnifiedNodeID(nodeID)
	if target.ID == "" {
		return NodeSnapshot{ID: nodeID, Name: nodeID, Resolved: false}
	}
	if basetypes.IsSyntheticFilePath(target.FilePath) {
		target.FilePath = ""
		target.StartLine = 0
		target.StartCol = 0
	}
	return NodeSnapshot{
		ID: nodeID, Kind: target.NodeKind, Name: target.Name, QualName: target.QualName,
		PkgName: target.PkgName, TypeName: target.TypeName, Method: target.Method,
		FilePath: target.FilePath, StartLine: target.StartLine, StartCol: target.StartCol,
		Language: target.Language, Ecosys: target.Ecosys, RepoPrefix: target.RepoPrefix,
		WorkspaceID: target.WorkspaceID, ProjectID: target.ProjectID, ArgCount: cloneInt(target.ArgCount),
		Resolved: target.IsResolved,
	}
}

// nodeSpan converts a node definition position into a source span.
func nodeSpan(node *basetypes.Node) SourceSpan {
	endLine := node.EndLine
	if endLine <= 0 {
		endLine = node.StartLine
	}
	return SourceSpan{FilePath: node.FilePath, StartLine: node.StartLine, StartCol: node.StartCol, EndLine: endLine, EndCol: node.EndCol}
}

// sourceFileForNode converts node scope metadata into a source file request.
func sourceFileForNode(node *basetypes.Node) SourceFile {
	return SourceFile{RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID, Path: node.FilePath}
}

// candidateIndex indexes endpoint evidence by its concrete node ID.
func candidateIndex(candidates []SeedCandidate) map[string]SeedCandidate {
	index := make(map[string]SeedCandidate, len(candidates))
	for _, candidate := range candidates {
		if candidate.Node != nil && candidate.Node.ID != "" {
			index[candidate.Node.ID] = candidate
		}
	}
	return index
}

// makeEndpoint combines a node snapshot with matching seed evidence.
func makeEndpoint(snapshot NodeSnapshot, candidates map[string]SeedCandidate) VulnerabilityEndpoint {
	endpoint := VulnerabilityEndpoint{Node: snapshot}
	if candidate, ok := candidates[snapshot.ID]; ok {
		endpoint.Score = candidate.Score
		endpoint.Reason = candidate.Reason
		endpoint.Ambiguous = candidate.Ambiguous
		endpoint.Evidence = append([]string(nil), candidate.Evidence...)
	}
	return endpoint
}

// clonePath copies path slices while preserving original edge pointers.
func clonePath(path Path) Path {
	return Path{Nodes: append([]string(nil), path.Nodes...), Edges: append([]*basetypes.Edge(nil), path.Edges...), Confidence: path.Confidence}
}

// cloneInt copies an optional argument count pointer.
func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copyValue := *value
	return &copyValue
}

// cloneMeta copies the top-level node metadata map.
func cloneMeta(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	copyValue := make(map[string]any, len(value))
	for key, item := range value {
		copyValue[key] = item
	}
	return copyValue
}

// cloneNodeMap copies raw node values so callers can retain a stable result snapshot.
func cloneNodeMap(nodes map[string]*basetypes.Node) map[string]*basetypes.Node {
	if len(nodes) == 0 {
		return nil
	}
	copyNodes := make(map[string]*basetypes.Node, len(nodes))
	for id, node := range nodes {
		if node == nil {
			continue
		}
		copyNode := *node
		copyNode.ArgCount = cloneInt(node.ArgCount)
		copyNode.Meta = cloneMeta(node.Meta)
		copyNodes[id] = &copyNode
	}
	return copyNodes
}

// collectResultNodes loads all path and endpoint nodes available from a graph reader.
func collectResultNodes(reader graph_store.Reader, result QueryResult, candidateGroups ...[]SeedCandidate) map[string]*basetypes.Node {
	if reader == nil {
		return nil
	}
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	for _, path := range result.Paths {
		for _, id := range path.Nodes {
			if id != "" {
				if _, exists := seen[id]; !exists {
					seen[id] = struct{}{}
					ids = append(ids, id)
				}
			}
		}
	}
	for _, candidates := range candidateGroups {
		for _, candidate := range candidates {
			if candidate.Node != nil && candidate.Node.ID != "" {
				if _, exists := seen[candidate.Node.ID]; !exists {
					seen[candidate.Node.ID] = struct{}{}
					ids = append(ids, candidate.Node.ID)
				}
			}
		}
	}
	return cloneNodeMap(reader.GetNodesByIDs(ids))
}

func collectResultNodesContext(ctx context.Context, reader graph_store.ContextNodeReader, result QueryResult, candidateGroups ...[]SeedCandidate) (map[string]*basetypes.Node, error) {
	if reader == nil {
		return nil, nil
	}
	ids := resultNodeIDs(result, candidateGroups...)
	nodes, err := reader.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	return cloneNodeMap(nodes), nil
}

func resultNodeIDs(result QueryResult, candidateGroups ...[]SeedCandidate) []string {
	ids := make([]string, 0)
	seen := make(map[string]struct{})
	add := func(id string) {
		if id == "" {
			return
		}
		if _, exists := seen[id]; exists {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, path := range result.Paths {
		for _, id := range path.Nodes {
			add(id)
		}
	}
	for _, candidates := range candidateGroups {
		for _, candidate := range candidates {
			if candidate.Node != nil {
				add(candidate.Node.ID)
			}
		}
	}
	return ids
}
