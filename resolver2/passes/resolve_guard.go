// Package passes 提供 resolver2 的后处理 pass 插件。
//
// resolve_guard.go 包含跨包名称匹配守卫和边克隆池。
package passes

import (
	"path/filepath"
	"strings"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ──────────────────────────── 跨包守卫 ────────────────────────────

// buildImportClosure 构建调用方文件 → 可到达目录集合的映射。
func buildImportClosure(g graph_store.Store) map[string]map[string]struct{} {
	closure := make(map[string]map[string]struct{})
	add := func(file, dir string) {
		if file == "" || dir == "" {
			return
		}
		set := closure[file]
		if set == nil {
			set = make(map[string]struct{})
			closure[file] = set
		}
		set[dir] = struct{}{}
	}
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}

	var imports []*basetypes.Edge
	ids := make(map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if strings.HasPrefix(e.To, unresolvedPrefix) ||
			strings.HasPrefix(e.To, "ext::") ||
			basetypes.IsStdlibSource(e.To) ||
			strings.HasPrefix(e.To, "dep::") {
			continue
		}
		imports = append(imports, e)
		if e.From != "" {
			ids[e.From] = struct{}{}
		}
		if e.To != "" {
			ids[e.To] = struct{}{}
		}
	}
	if len(imports) == 0 {
		return closure
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	nodes := g.GetNodesByIDs(idList)
	for _, e := range imports {
		callerFile := e.SourceFile
		if n := nodes[e.From]; n != nil && n.FilePath != "" {
			callerFile = n.FilePath
		}
		if target := nodes[e.To]; target != nil && target.FilePath != "" {
			add(callerFile, filepath.Dir(target.FilePath))
		}
	}
	return closure
}

// guardCrossPackageCallEdges 检查并回退弱置信度跨包调用边。
func guardCrossPackageCallEdges(g graph_store.Store, closure map[string]map[string]struct{}, jobs []reindexJob) int {
	if len(jobs) == 0 {
		return 0
	}
	var provBatch []graph_store.EdgeProvenanceUpdate
	var reindexBatch []graph_store.EdgeReindex

	for i := range jobs {
		j := &jobs[i]
		if !isCallLikeEdge(j.kind) {
			continue
		}
		origin := j.origin
		if origin == "" {
			origin = basetypes.OriginTierByEdge(j.kind, j.confidence, "")
		}
		if origin != basetypes.OriginTextMatched && origin != basetypes.OriginASTInferred {
			continue
		}
		if !isBareNameCallTarget(j.oldTo) {
			continue
		}
		callerFile := edgeCallerFile(g, j.edge)
		target := g.GetNode(j.newTo)
		if callerFile == "" || target == nil {
			continue
		}
		if targetImportReachable(callerFile, target, closure) {
			continue
		}
		oldResolved := j.edge.To
		provBatch = append(provBatch, graph_store.EdgeProvenanceUpdate{
			Edge: j.edge, NewOrigin: "",
		})
		j.edge.To = j.oldTo
		j.edge.Confidence = 0
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{
			Edge: j.edge, OldTo: oldResolved,
		})
	}
	if len(provBatch) > 0 {
		g.SetEdgeProvenanceBatch(provBatch)
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return len(reindexBatch)
}

func isBareNameCallTarget(target string) bool {
	rest, ok := strings.CutPrefix(target, unresolvedPrefix)
	if !ok || rest == "" {
		return false
	}
	rest = strings.TrimPrefix(rest, "*.")
	if rest == "" {
		return false
	}
	return !strings.Contains(rest, "::")
}

func isCallLikeEdge(k basetypes.EdgeKind) bool {
	return k == basetypes.EdgeCalls || k == basetypes.EdgeReferences
}

func edgeCallerFile(g graph_store.Store, e *basetypes.Edge) string {
	if n := g.GetNode(e.From); n != nil && n.FilePath != "" {
		return n.FilePath
	}
	return e.SourceFile
}

func targetImportReachable(callerFile string, target *basetypes.Node, closure map[string]map[string]struct{}) bool {
	if target.FilePath == "" {
		return true
	}
	callerDir := filepath.Dir(callerFile)
	targetDir := filepath.Dir(target.FilePath)
	if targetDir == callerDir {
		return true
	}
	dirs, ok := closure[callerFile]
	if !ok {
		return true
	}
	_, reachable := dirs[targetDir]
	return reachable
}

// ──────────────────────────── 边克隆池 ────────────────────────────

var resolverClonePool = sync.Pool{
	New: func() any { return &basetypes.Edge{} },
}

// cloneEdgeForResolve 创建边的深拷贝，供 worker 安全并发使用。
func cloneEdgeForResolve(e *basetypes.Edge) *basetypes.Edge {
	clone := resolverClonePool.Get().(*basetypes.Edge)
	*clone = *e
	if clone.Meta != nil {
		dup := make(map[string]any, len(clone.Meta))
		for k, v := range clone.Meta {
			dup[k] = v
		}
		clone.Meta = dup
	}
	return clone
}

// releaseResolverClone 将 clone 归还到池中。
func releaseResolverClone(clone *basetypes.Edge) {
	if clone == nil {
		return
	}
	*clone = basetypes.Edge{}
	resolverClonePool.Put(clone)
}
