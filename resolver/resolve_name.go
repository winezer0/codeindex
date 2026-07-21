package resolver

import (
	"path/filepath"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// resolveByName 按仓库、可达目录和工作区层级解析名称。
func (r *Resolver) resolveByName(ctx *ResolverContext, edge *basetypes.Edge, target string) bool {
	candidates := append([]*basetypes.Node(nil), ctx.nodesByName[target]...)
	caller := r.callerNode(ctx, edge)
	candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, caller))
	if len(candidates) == 0 {
		return false
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	callerRepo := callerPkgName(caller)
	if candidate := firstCallable(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && pkgName(node) == callerRepo
	}); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceExactTarget)
	}
	callerFile := callerFilePath(caller, edge)
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[callerFile]); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceReachableImport)
	}
	if candidate, scoped := r.workspaceCandidate(candidates, callerRepo, true); scoped {
		if candidate == nil {
			return false
		}
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceWorkspaceMatch, "resolve_by_name_workspace")
	}
	candidate := firstCallable(candidates, func(*basetypes.Node) bool { return true })
	return rewriteTextTarget(edge, candidate, candidates, ConfidenceGlobalFallback, "resolve_by_name_fallback")
}

// resolveImportedCall 按结构化导入、可达目录和仓库层级解析调用。
func (r *Resolver) resolveImportedCall(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) bool {
	methodName := target.Method
	if methodName == "" {
		methodName = target.Name
	}
	if methodName == "" {
		return false
	}
	if edge.Kind == basetypes.EdgeCalls && edgeReceiverType(edge) != "" {
		if r.resolveReceiverCall(ctx, edge, methodName) {
			return true
		}
		return r.resolveUnmatchedReceiverCall(edge, target, methodName)
	}
	caller := r.callerNode(ctx, edge)
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[methodName], languageHint(edge, caller))
	if len(candidates) == 0 {
		return false
	}
	callerRepo := callerPkgName(caller)
	if candidate := importedPathCandidate(candidates, callerRepo, target.PkgName); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceImportPath)
	}
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[callerFilePath(caller, edge)]); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceReachableImport)
	}
	if candidate := repositoryCandidate(candidates, callerRepo); candidate != nil {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceRepositoryFallback, "resolve_imported_call_repo_fallback")
	}
	if candidate, scoped := r.workspaceCandidate(candidates, callerRepo, true); scoped && candidate != nil {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceWorkspaceMatch, "resolve_imported_call_workspace")
	}
	if candidate, scoped := r.workspaceCandidate(candidates, callerRepo, false); scoped {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceGlobalFallback, "resolve_imported_call_workspace_fallback")
	}
	return rewriteTextTarget(edge, candidates[0], candidates, ConfidenceGlobalFallback, "resolve_imported_call_fallback")
}

// importedPathCandidate 返回同仓库且目录匹配 import path 的候选。
func importedPathCandidate(candidates []*basetypes.Node, callerRepo, importPath string) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		if callerRepo == "" || (pkgName(node) != callerRepo && node.RepoPrefix != callerRepo) || node.FilePath == "" {
			return false
		}
		return dirMatchesImport(filepath.ToSlash(filepath.Dir(node.FilePath)), importPath)
	})
}

// reachableCandidate 返回位于调用方可达目录的首个候选。
func reachableCandidate(candidates []*basetypes.Node, dirs map[string]struct{}) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		if node.FilePath == "" {
			return false
		}
		_, ok := dirs[filepath.ToSlash(filepath.Dir(node.FilePath))]
		return ok
	})
}

// repositoryCandidate 返回同仓库候选。
func repositoryCandidate(candidates []*basetypes.Node, callerRepo string) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && (node.RepoPrefix == callerRepo || node.PkgName == callerRepo)
	})
}

// workspaceCandidate 返回同工作区候选及工作区约束是否生效。
func (r *Resolver) workspaceCandidate(candidates []*basetypes.Node, callerRepo string, excludeCaller bool) (*basetypes.Node, bool) {
	if r.workspaceMembership == nil || callerRepo == "" {
		return nil, false
	}
	callerWorkspace := r.workspaceMembership(callerRepo)
	if callerWorkspace == "" {
		return nil, false
	}
	candidate := firstCandidate(candidates, func(node *basetypes.Node) bool {
		repo := node.RepoPrefix
		if repo == "" {
			repo = node.PkgName
		}
		return repo != "" && (!excludeCaller || repo != callerRepo) && r.workspaceMembership(repo) == callerWorkspace
	})
	return candidate, true
}

// firstCallable 返回满足条件的首个可调用节点。
func firstCallable(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && isCallableNode(candidate) && matches(candidate) {
			return candidate
		}
	}
	return nil
}

// firstCandidate 返回满足条件的首个候选节点。
func firstCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && matches(candidate) {
			return candidate
		}
	}
	return nil
}

// rewriteResolvedTarget 写入结构化解析结果。
func rewriteResolvedTarget(edge *basetypes.Edge, candidate *basetypes.Node, confidence float64) bool {
	if candidate == nil {
		return false
	}
	edge.To = candidate.ID
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginASTResolved
	return true
}

// rewriteTextTarget 写入降级名称匹配结果并保留候选诊断。
func rewriteTextTarget(edge *basetypes.Edge, candidate *basetypes.Node, candidates []*basetypes.Node, confidence float64, reason string) bool {
	if candidate == nil {
		return false
	}
	edge.To = candidate.ID
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginTextMatched
	annotateCandidateMeta(edge, candidates, reason)
	return true
}
