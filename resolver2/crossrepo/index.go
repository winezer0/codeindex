package crossrepo

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// buildDirIndexes 遍历图一次，填充两个用于 resolveImport 的查找映射：
// dirIndex（精确目录匹配）和 lastDirIndex（末段匹配）。
func buildDirIndexes(cr *CrossRepoResolver) {
	cr.dirIndex = make(map[string][]*basetypes.Node, 128)
	cr.lastDirIndex = make(map[string][]*basetypes.Node, 128)
	for n := range cr.Graph.NodesByKind(basetypes.KindFile) {
		dir := filepath.ToSlash(filepath.Dir(n.FilePath))
		cr.dirIndex[dir] = append(cr.dirIndex[dir], n)
		last := lastPathComponent(dir)
		if last != "" && last != dir {
			cr.lastDirIndex[last] = append(cr.lastDirIndex[last], n)
		}
	}
}

// clearDirIndexes 清空目录索引（趟结束后释放内存）。
func clearDirIndexes(cr *CrossRepoResolver) {
	cr.dirIndex = nil
	cr.lastDirIndex = nil
}

// buildDepModuleIndex 从 dep:: contract 节点构建模块索引。
func buildDepModuleIndex(cr *CrossRepoResolver) {
	by := make(map[string][]depModuleEntry)
	for n := range cr.Graph.NodesByKind(basetypes.KindContract) {
		mp := extractModulePath(n.ID)
		if mp == "" || strings.Contains(mp, "::") {
			continue
		}
		by[n.PkgName] = append(by[n.PkgName], depModuleEntry{
			modulePath: mp,
			node:       n,
		})
	}
	for k := range by {
		entries := by[k]
		sort.Slice(entries, func(i, j int) bool {
			return len(entries[i].modulePath) > len(entries[j].modulePath)
		})
	}
	cr.depModuleIndex = by
}

// clearDepModuleIndex 清空 dep 模块索引。
func clearDepModuleIndex(cr *CrossRepoResolver) {
	cr.depModuleIndex = nil
}

// lookupDepModule 返回模块路径为 importPath 前缀的 dep::<module> contract 节点，
// 作用域限定为 callerRepo。
func lookupDepModule(cr *CrossRepoResolver, callerRepo, importPath string) *basetypes.Node {
	for _, entry := range cr.depModuleIndex[callerRepo] {
		if importPath == entry.modulePath || strings.HasPrefix(importPath, entry.modulePath+"/") {
			return entry.node
		}
	}
	return nil
}

// buildReachableReposIndex 遍历每一条已解析的 EdgeImports 边，按调用方文件记录
// 该文件导入的仓库前缀集合——这是跨仓库名称后备方案的导入可达性证据门控。
func buildReachableReposIndex(cr *CrossRepoResolver) {
	idx := make(map[string]map[string]struct{})
	var imports []*basetypes.Edge
	ids := make(map[string]struct{})
	for e := range cr.Graph.EdgesByKind(basetypes.EdgeImports) {
		imports = append(imports, e)
		if e.To != "" {
			ids[e.To] = struct{}{}
		}
	}
	if len(imports) == 0 {
		cr.reachableReposByFile = idx
		return
	}
	idList := make([]string, 0, len(ids))
	for id := range ids {
		idList = append(idList, id)
	}
	nodes := cr.Graph.GetNodesByIDs(idList)
	for _, e := range imports {
		to := nodes[e.To]
		if to == nil || to.PkgName == "" {
			continue
		}
		set := idx[e.From]
		if set == nil {
			set = make(map[string]struct{})
			idx[e.From] = set
		}
		set[to.PkgName] = struct{}{}
	}
	cr.reachableReposByFile = idx
}

// clearReachableReposIndex 清空导入可达性索引。
func clearReachableReposIndex(cr *CrossRepoResolver) {
	cr.reachableReposByFile = nil
}

// reachabilityChecker 返回一个 per-edge closure，报告 e 的调用方能否访问 targetRepo
// 中的候选节点。它在构造时捕获调用方仓库和导入可达性集合，避免每条候选逐一调用
// cachedGetNode。
func reachabilityChecker(cr *CrossRepoResolver, e *basetypes.Edge) func(targetRepo string) bool {
	callerRepo := callerPkgName(cr, e)
	reachableRepos := cr.reachableReposByFile[callerFileID(cr, e)]
	return func(targetRepo string) bool {
		if targetRepo == "" || targetRepo == callerRepo {
			return true
		}
		if reachableRepos == nil {
			return false
		}
		_, ok := reachableRepos[targetRepo]
		return ok
	}
}

// callerFileID 返回拥有边 From 符号的文件的图 ID。
func callerFileID(cr *CrossRepoResolver, e *basetypes.Edge) string {
	if from := cr.Graph.GetNode(e.From); from != nil {
		if from.Kind == basetypes.KindFile {
			return from.ID
		}
		if from.FilePath != "" {
			return from.FilePath
		}
	}
	return e.SourceFile
}

// callerPkgName 返回拥有边 From 字段的节点的 PkgName。
func callerPkgName(cr *CrossRepoResolver, e *basetypes.Edge) string {
	fromNode := cr.Graph.GetNode(e.From)
	if fromNode != nil {
		return fromNode.PkgName
	}
	return ""
}
