package graph_memory

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// FileEditingContext 获取文件编辑上下文（内存参考实现）
// 等价组合查询：获取文件内所有符号 + 逐个查询函数/方法的调用方、调用链，
// 仅针对函数、方法类节点做边界限定。磁盘后端可将多步查询整合为批量查询，统一返回结果集
// kinds 参数用于指定被视作调用目标的节点类型（通常为函数、方法）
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

// FileImporters 内存实现：查询指定文件的所有导入方
// 遍历所有导入类型边，匹配两类导入目标：文件节点、文件内符号节点
// 内存端为全量遍历过滤；磁盘后端依托索引优化为单次条件查询
func (g *Graph) FileImporters(filePath string) []graph_store.FileImporterRow {
	// 文件路径为空，直接返回 nil
	if filePath == "" {
		return nil
	}

	var out []graph_store.FileImporterRow
	// 遍历所有导入类型的边
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		// 过滤空边
		if e == nil {
			continue
		}
		// 获取边目标节点
		targetNode := g.GetNode(e.To)
		if targetNode == nil {
			continue
		}

		// 匹配规则：兼容两种导入形态
		// 1. 直接导入文件：目标节点ID = 文件路径
		// 2. 导入文件内符号：目标节点文件路径 = 目标文件路径
		if targetNode.FilePath != filePath && targetNode.ID != filePath {
			continue
		}

		// 获取边来源节点（导入方）
		srcNode := g.GetNode(e.From)
		if srcNode == nil {
			continue
		}

		// 组装导入方信息并加入结果集
		out = append(out, graph_store.FileImporterRow{
			FromFile: srcNode.FilePath,
			FromID:   srcNode.ID,
			FromName: srcNode.Name,
			FromKind: srcNode.Kind,
		})
	}
	return out
}

// FileImportCounts 内存实现：统计文件被导入次数
// 遍历所有导入类型边，按目标文件路径分组计数；兼容两种索引形态：
// 1. 导入文件内符号：取节点 FilePath
// 2. 直接导入文件节点：节点 ID 即为文件路径
// 支持作用域范围限制，仅统计指定目标节点；磁盘后端可规避全量边遍历与节点查询，性能更优
// 非空但内容为空的 scope 直接返回 nil，不会扫描全图数据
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

// GetFileNodes 获取指定文件中定义的所有节点
// 遍历全部分片，依托文件维度索引汇总数据并返回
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

// EvictFile 驱逐指定文件：删除该文件下所有节点，以及关联的全部边
// 单个文件的节点可能分布在多个分片（节点ID哈希结果不同），因此该多分片操作需加全局写锁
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
	// id → source-repo captured BEFORE we delete the node from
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

// FileSymbolNamesByPaths 按文件路径批量提取文件内符号名称（内存参考实现）
// 遍历每个指定路径下的所有节点，按节点类型过滤，最终以「文件路径+符号名」为维度输出结果
// 同一文件内重复出现的同名符号会自动合并为单条记录，避免索引多次写入造成数据冗余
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
