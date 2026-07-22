package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// FileEditingContext retrieves the file editing context (in-memory reference implementation).
// Equivalent composite query: fetches all symbols in the file + queries callers and callees
// for each function / method, scoped to function- and method-typed nodes only. The on-disk
// backend can consolidate the multi-step queries into a batch query and return the result set
// as a whole. The kinds parameter specifies which node types are treated as call targets
// (typically functions and methods).
func (g *Graph) FileEditingContext(filePath string, kinds []basetypes.NodeKind) *graph_store.FileEditingContextResult {
	if filePath == "" {
		return nil
	}
	nodes := g.GetFileNodes(filePath)
	if len(nodes) == 0 {
		return nil
	}
	kset := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	res := &graph_store.FileEditingContextResult{}
	var fileNodeID string
	var defNodeIDs []string
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if n.Kind == basetypes.KindFile {
			res.FileNode = n
			fileNodeID = n.ID
			continue
		}
		res.Defines = append(res.Defines, n)
		if _, ok := kset[n.Kind]; ok {
			defNodeIDs = append(defNodeIDs, n.ID)
		}
	}
	if fileNodeID != "" {
		for _, e := range g.GetOutEdges(fileNodeID) {
			if e == nil {
				continue
			}
			if e.Kind == basetypes.EdgeImports {
				res.Imports = append(res.Imports, e)
			}
		}
	}
	if len(defNodeIDs) == 0 {
		return res
	}
	inEdges := g.GetInEdgesByNodeIDs(defNodeIDs)
	outEdges := g.GetOutEdgesByNodeIDs(defNodeIDs)
	callerIDSet := make(map[string]struct{})
	calleeIDSet := make(map[string]struct{})
	for _, id := range defNodeIDs {
		for _, e := range inEdges[id] {
			if e == nil || e.Kind != basetypes.EdgeCalls {
				continue
			}
			if e.From == "" {
				continue
			}
			callerIDSet[e.From] = struct{}{}
		}
		for _, e := range outEdges[id] {
			if e == nil || e.Kind != basetypes.EdgeCalls {
				continue
			}
			if e.To == "" {
				continue
			}
			calleeIDSet[e.To] = struct{}{}
		}
	}
	callerIDs := make([]string, 0, len(callerIDSet))
	for id := range callerIDSet {
		callerIDs = append(callerIDs, id)
	}
	calleeIDs := make([]string, 0, len(calleeIDSet))
	for id := range calleeIDSet {
		calleeIDs = append(calleeIDs, id)
	}
	callerNodes := g.GetNodesByIDs(callerIDs)
	calleeNodes := g.GetNodesByIDs(calleeIDs)
	for _, id := range callerIDs {
		n := callerNodes[id]
		if n == nil || n.FilePath == filePath {
			continue
		}
		res.CalledBy = append(res.CalledBy, n)
	}
	for _, id := range calleeIDs {
		n := calleeNodes[id]
		if n == nil || n.FilePath == filePath {
			continue
		}
		res.Calls = append(res.Calls, n)
	}
	return res
}

// FileImporters (in-memory): queries all importers of the specified file.
// Iterates over import-typed edges and matches two import targets: file nodes and
// symbol nodes within the file. The in-memory side is a full scan-and-filter; the
// on-disk backend optimizes this to a single conditional query via its index.
func (g *Graph) FileImporters(filePath string) []graph_store.FileImporterRow {
	// Empty file path; return nil immediately
	if filePath == "" {
		return nil
	}

	var out []graph_store.FileImporterRow
	// Iterate over all import-typed edges
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		// Skip nil edges
		if e == nil {
			continue
		}
		// Get the edge's target node
		targetNode := g.GetNode(e.To)
		if targetNode == nil {
			continue
		}

		// Matching rule: supports both import shapes
		// 1. Direct file import: target node ID == file path
		// 2. Symbol-in-file import: target node file path == target file path
		if targetNode.FilePath != filePath && targetNode.ID != filePath {
			continue
		}

		// Get the edge's source node (importer)
		srcNode := g.GetNode(e.From)
		if srcNode == nil {
			continue
		}

		// Assemble importer info and append to result set
		out = append(out, graph_store.FileImporterRow{
			FromFile: srcNode.FilePath,
			FromID:   srcNode.ID,
			FromName: srcNode.Name,
			FromKind: srcNode.Kind,
		})
	}
	return out
}

// FileImportCounts (in-memory): counts how many times each file is imported.
// Iterates import-typed edges and tallies by target file path; supports both index shapes:
// 1. Importing a symbol within a file: uses the node's FilePath
// 2. Importing a file node directly: the node ID is the file path
// Supports scope restriction to only count specified target nodes; the on-disk backend
// can avoid the full edge scan and node lookups for better performance.
// A non-nil but empty scope returns nil without scanning the whole graph.
func (g *Graph) FileImportCounts(scope []string) []graph_store.FileImportCountRow {
	if scope != nil && len(scope) == 0 {
		return nil
	}
	var allowed map[string]struct{}
	if scope != nil {
		allowed = make(map[string]struct{}, len(scope))
		for _, id := range scope {
			if id == "" {
				continue
			}
			allowed[id] = struct{}{}
		}
		if len(allowed) == 0 {
			return nil
		}
	}
	counts := map[string]int{}
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e == nil {
			continue
		}
		target := g.GetNode(e.To)
		if target == nil {
			continue
		}
		if allowed != nil {
			if _, ok := allowed[target.ID]; !ok {
				continue
			}
		}
		path := target.FilePath
		if path == "" {
			path = target.ID
		}
		if path == "" {
			continue
		}
		counts[path]++
	}
	if len(counts) == 0 {
		return nil
	}
	out := make([]graph_store.FileImportCountRow, 0, len(counts))
	for p, c := range counts {
		out = append(out, graph_store.FileImportCountRow{FilePath: p, Count: c})
	}
	return out
}

// GetFileNodes returns all nodes defined in the specified file.
// Traverses all shards and aggregates data via the file-dimension index.
func (g *Graph) GetFileNodes(filePath string) []*basetypes.Node {
	var out []*basetypes.Node
	for _, s := range g.shards {
		s.mu.RLock()
		if src := s.byFile[filePath]; len(src) > 0 {
			out = append(out, src...)
		}
		s.mu.RUnlock()
	}
	return out
}

// EvictFile evicts the specified file: deletes all nodes under the file and all associated
// edges. A single file's nodes may be distributed across multiple shards (because their
// node IDs hash differently), so this multi-shard operation requires the global write lock.
func (g *Graph) EvictFile(filePath string) (nodesRemoved, edgesRemoved int) {
	g.lockAllWrite()
	defer g.unlockAllWrite()

	// Gather nodes across shards.
	var nodes []*basetypes.Node
	for _, s := range g.shards {
		nodes = append(nodes, s.byFile[filePath]...)
	}
	if len(nodes) == 0 {
		return 0, 0
	}
	// id -> source-repo captured BEFORE we delete the node from
	// s.nodes; evictEdgesLocked needs the repo to debit per-repo
	// edge counters and the live node would already be gone.
	evictedIDs := make(map[string]string, len(nodes))
	for _, n := range nodes {
		evictedIDs[n.ID] = n.RepoPrefix
	}

	for _, n := range nodes {
		s := g.shardFor(n.ID)
		s.repoNodeRemove(n)
		delete(s.nodes, n.ID)
		if n.QualName != "" {
			if cur, ok := s.byQual[n.QualName]; ok && cur.ID == n.ID {
				delete(s.byQual, n.QualName)
			}
		}
		removeNodeFromBucket(s.byName, s.byNameIdx, n.Name, n.ID)
		removeNodeFromBucket(s.byFile, s.byFileIdx, filePath, n.ID)
		if n.RepoPrefix != "" {
			removeNodeFromBucket(s.byRepo, s.byRepoIdx, n.RepoPrefix, n.ID)
		}
	}
	nodesRemoved = len(nodes)

	edgesRemoved = g.evictEdgesLocked(evictedIDs)
	return nodesRemoved, edgesRemoved
}

// FileSymbolNamesByPaths batch-extracts symbol names by file path (in-memory reference).
// Iterates all nodes under each specified path, filters by node type, and outputs results
// keyed by (file path + symbol name). Duplicate symbol names within the same file are
// automatically merged into a single record, avoiding redundant index writes.
func (g *Graph) FileSymbolNamesByPaths(paths []string, kinds []basetypes.NodeKind) []graph_store.FileSymbolNameRow {
	if len(paths) == 0 {
		return nil
	}
	kset := make(map[basetypes.NodeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if k == "" {
			continue
		}
		kset[k] = struct{}{}
	}
	seen := make(map[string]struct{})
	dedupKey := func(p, name string) string { return p + "\x00" + name }
	var out []graph_store.FileSymbolNameRow
	for _, p := range paths {
		if p == "" {
			continue
		}
		for _, n := range g.GetFileNodes(p) {
			if n == nil || n.Name == "" {
				continue
			}
			if len(kset) > 0 {
				if _, ok := kset[n.Kind]; !ok {
					continue
				}
			}
			k := dedupKey(p, n.Name)
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, graph_store.FileSymbolNameRow{FilePath: p, Name: n.Name})
		}
	}
	return out
}
