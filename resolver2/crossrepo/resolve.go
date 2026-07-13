package crossrepo

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/parser/basetypes"
)

// resolveEdge 将一条未解析边分发到跨仓库解析路径；当解析将 To target 抬升后，
// 将重绑定任务追加到 batch 而非逐条提交 ReindexEdge 事务。
func resolveEdge(cr *CrossRepoResolver, e *basetypes.Edge, stats *CrossRepoStats, batch *[]graph_store.EdgeReindex) {
	oldTo := e.To
	target := repoutils.UnresolvedName(e.To)
	if target == "" {
		target = strings.TrimPrefix(e.To, unresolvedPrefix)
	}

	switch {
	case strings.HasPrefix(target, "import::"):
		resolveImport(cr, e, strings.TrimPrefix(target, "import::"), stats)
	case strings.HasPrefix(target, "*."):
		resolveMethodCall(cr, e, strings.TrimPrefix(target, "*."), stats)
	case e.Kind == basetypes.EdgeExtends || e.Kind == basetypes.EdgeImplements || e.Kind == basetypes.EdgeComposes:
		stats.Unresolved++
	default:
		resolveFunctionCall(cr, e, target, stats)
	}

	if e.To != oldTo {
		*batch = append(*batch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
}

// resolveFunctionCall 解析跨仓库的函数调用边。
func resolveFunctionCall(cr *CrossRepoResolver, e *basetypes.Edge, funcName string, stats *CrossRepoStats) {
	candidates := ScopedCandidates(cr, e, funcName)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerRepo := callerPkgName(cr, e)
	callerWS := callerWorkspaceID(cr, e)
	reachable := reachabilityChecker(cr, e)

	// 1. 优先同仓库匹配。
	for _, c := range candidates {
		if (c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod) &&
			c.PkgName == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	// 2. 跨仓库后备：首个通过两层证据门控的函数/方法匹配——
	//    (a) 导入可达性  (b) 工作区边界。
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod {
			continue
		}
		if !reachable(c.PkgName) {
			continue
		}
		if !CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.PkgName]++
		return
	}

	stats.Unresolved++
}

// resolveImport 解析跨仓库的 import 边。
func resolveImport(cr *CrossRepoResolver, e *basetypes.Edge, importPath string, stats *CrossRepoStats) {
	callerRepo := callerPkgName(cr, e)
	callerWS := callerWorkspaceID(cr, e)

	importPath, npmAliased := rewriteNpmAliasImport(cr.npmAlias, e.SourceFile, importPath)

	// 查找具有匹配限定名的包节点。
	if node := CachedGetNodeByQualName(cr, importPath); node != nil {
		picked := node
		if !CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(picked), importPath) {
			picked = PickQualNameCandidate(cr, callerWS, importPath, node)
		}
		if picked != nil {
			e.To = picked.ID
			if picked.PkgName != callerRepo {
				e.CrossRepo = true
				stats.CrossRepoEdges++
				stats.ByRepo[picked.PkgName]++
			}
			stats.Resolved++
			return
		}
	}

	// 查找目录匹配导入路径的文件节点。
	collectAll := cr.workspaceMembers != nil
	var sameRepo *basetypes.Node
	var sameRepoAll, crossRepoAll []*basetypes.Node
	consider := func(n *basetypes.Node) {
		if n.Kind != basetypes.KindFile {
			return
		}
		if n.PkgName == callerRepo {
			if sameRepo == nil {
				sameRepo = n
			}
			if collectAll {
				sameRepoAll = append(sameRepoAll, n)
			}
			return
		}
		if dirMatchesImport(filepath.ToSlash(filepath.Dir(n.FilePath)), importPath) {
			crossRepoAll = append(crossRepoAll, n)
		}
	}
	stop := func() bool { return sameRepo != nil && !collectAll }
	if cr.dirIndex != nil {
		for _, n := range cr.dirIndex[importPath] {
			consider(n)
			if stop() {
				break
			}
		}
		if sameRepo == nil || collectAll {
			for _, n := range cr.lastDirIndex[lastPathComponent(importPath)] {
				consider(n)
				if stop() {
					break
				}
			}
		}
	} else {
		for n := range cr.Graph.NodesByKind(basetypes.KindFile) {
			dir := filepath.ToSlash(filepath.Dir(n.FilePath))
			if strings.HasSuffix(dir, lastPathComponent(importPath)) || dir == importPath {
				consider(n)
				if stop() {
					break
				}
			}
		}
	}

	if sameRepo != nil {
		if ws := PreferSameWorkspaceFile(cr, e.SourceFile, sameRepoAll); ws != nil {
			sameRepo = ws
		}
		e.To = sameRepo.ID
		stats.Resolved++
		return
	}
	if picked := PickImportCandidate(cr, callerWS, importPath, crossRepoAll); picked != nil {
		e.To = picked.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[picked.PkgName]++
		return
	}

	// 尝试从调用方的 go.mod 查找 dep::<module> contract。
	if depNode := lookupDepModule(cr, callerRepo, importPath); depNode != nil {
		e.To = depNode.ID
		stats.Resolved++
		return
	}

	// npm-alias 子路径后备。
	if npmAliased {
		if pkg := npmPackagePrefix(importPath); pkg != "" {
			if node := CachedGetNodeByQualName(cr, pkg); node != nil &&
				CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(node), pkg) {
				e.To = node.ID
				if node.PkgName != callerRepo {
					e.CrossRepo = true
					stats.CrossRepoEdges++
					stats.ByRepo[node.PkgName]++
				}
				stats.Resolved++
				return
			}
		}
	}

	// 外部/不可解析的 import。
	e.To = basetypes.ToNode{
		NodeKind:   basetypes.KindImport,
		Name:       importPath,
		PkgName:    importPath,
		Source:     basetypes.SourceExt,
		IsResolved: true,
	}.ToString()
	stats.Unresolved++
}

// resolveMethodCall 解析跨仓库的方法调用边。
func resolveMethodCall(cr *CrossRepoResolver, e *basetypes.Edge, methodName string, stats *CrossRepoStats) {
	candidates := ScopedCandidates(cr, e, methodName)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerRepo := callerPkgName(cr, e)
	callerWS := callerWorkspaceID(cr, e)
	receiverType := edgeReceiverType(e)
	reachable := reachabilityChecker(cr, e)

	// 若有类型提示，先尝试精确类型匹配。
	if receiverType != "" {
		for _, c := range candidates {
			if c.Kind == basetypes.KindMethod &&
				c.PkgName == callerRepo &&
				nodeReceiverType(c) == receiverType {
				e.To = c.ID
				e.Confidence = 0.95
				stats.Resolved++
				return
			}
		}
		for _, c := range candidates {
			if c.Kind != basetypes.KindMethod || nodeReceiverType(c) != receiverType {
				continue
			}
			if !reachable(c.PkgName) {
				continue
			}
			if !CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), "") {
				continue
			}
			e.To = c.ID
			e.CrossRepo = true
			e.Confidence = 0.85
			stats.Resolved++
			stats.CrossRepoEdges++
			stats.ByRepo[c.PkgName]++
			return
		}
	}

	// 后备：仅名匹配（方法优先，其次函数）。
	for _, c := range candidates {
		if c.Kind == basetypes.KindMethod && c.PkgName == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindMethod {
			continue
		}
		if !reachable(c.PkgName) {
			continue
		}
		if !CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.PkgName]++
		return
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction && c.PkgName == callerRepo {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction {
			continue
		}
		if !reachable(c.PkgName) {
			continue
		}
		if !CrossWorkspaceEligible(cr, callerWS, candidateWorkspaceID(c), "") {
			continue
		}
		e.To = c.ID
		e.CrossRepo = true
		stats.Resolved++
		stats.CrossRepoEdges++
		stats.ByRepo[c.PkgName]++
		return
	}

	stats.Unresolved++
}
