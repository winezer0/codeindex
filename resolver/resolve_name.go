package resolver

import (
	"path"
	"sort"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// resolveByName resolves names by repository, reachable directory, and workspace tier.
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
	callerFile := canonicalGraphPath(callerFilePath(caller, edge))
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

// resolveImportedCall resolves calls by structured import, reachable directory, and repository tier.
func (r *Resolver) resolveImportedCall(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode) (bool, error) {
	if err := r.applyImportBinding(ctx, edge, &target); err != nil {
		return false, err
	}
	applyReceiverImportPath(edge, target.PkgName)
	methodName := target.Method
	if methodName == "" {
		methodName = target.Name
	}
	if methodName == "" {
		return false, nil
	}
	if stdlib.IsStdLib(target.Language, target.PkgName) ||
		(target.Language == "" && stdlib.IsStdLib(basetypes.LanguageGo, target.PkgName)) {
		return resolveStructuredExternalCall(edge, target), nil
	}
	if edge.Kind == basetypes.EdgeCalls && edgeReceiverType(edge) != "" {
		resolved, err := r.resolveReceiverCall(ctx, edge, methodName)
		if err != nil {
			return false, err
		}
		if resolved {
			return true, nil
		}
		return r.resolveUnmatchedReceiverCall(ctx, edge, target, methodName)
	}
	caller := r.callerNode(ctx, edge)
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[methodName], languageHint(edge, caller))
	if target.Language == basetypes.LanguageGo {
		candidates = filterCandidatesByTargetKind(candidates, target.NodeKind)
	}
	if len(candidates) == 0 {
		if resolveStructuredExternalCall(edge, target) {
			return true, nil
		}
		return false, nil
	}
	callerRepo := callerPkgName(caller)
	if candidate := importedPathCandidate(candidates, callerRepo, target.PkgName); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceImportPath), nil
	}
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[canonicalGraphPath(callerFilePath(caller, edge))]); candidate != nil {
		return rewriteResolvedTarget(edge, candidate, ConfidenceReachableImport), nil
	}
	if candidate := repositoryCandidate(candidates, callerRepo); candidate != nil {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceRepositoryFallback, "resolve_imported_call_repo_fallback"), nil
	}
	if candidate, scoped := r.workspaceCandidate(candidates, callerRepo, true); scoped && candidate != nil {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceWorkspaceMatch, "resolve_imported_call_workspace"), nil
	}
	if candidate, scoped := r.workspaceCandidate(candidates, callerRepo, false); scoped {
		return rewriteTextTarget(edge, candidate, candidates, ConfidenceGlobalFallback, "resolve_imported_call_workspace_fallback"), nil
	}
	return rewriteTextTarget(edge, candidates[0], candidates, ConfidenceGlobalFallback, "resolve_imported_call_fallback"), nil
}

// resolveStructuredExternalCall materializes an imported external call when no
// indexed provider exists, preserving import-path evidence over name fallback.
func resolveStructuredExternalCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || target.PkgName == "" {
		return false
	}
	isExternal := basetypes.IsExternalSource(edge.Source) ||
		stdlib.IsStdLib(target.Language, target.PkgName)
	if !isExternal {
		return false
	}
	target.IsResolved = true
	target.ID = ""
	edge.To = target.ToNodeID()
	if stdlib.IsStdLib(target.Language, target.PkgName) {
		edge.Source = basetypes.SourceStd
	} else if edge.Source == "" || basetypes.IsTransientSource(edge.Source) {
		edge.Source = basetypes.SourceDep
	}
	edge.Confidence = ConfidenceRepositoryFallback
	edge.Origin = basetypes.OriginASTInferred
	return true
}

// filterCandidatesByTargetKind preserves the parser's function-versus-method distinction for imported calls.
func filterCandidatesByTargetKind(candidates []*basetypes.Node, targetKind basetypes.NodeKind) []*basetypes.Node {
	if targetKind != basetypes.KindFunction && targetKind != basetypes.KindMethod {
		return candidates
	}
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && candidate.Kind == targetKind {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
}

// importedPathCandidate returns candidates in the same repository whose directory matches the import path.
func importedPathCandidate(candidates []*basetypes.Node, callerRepo, importPath string) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		if callerRepo == "" || (pkgName(node) != callerRepo && node.RepoPrefix != callerRepo) || node.FilePath == "" {
			return false
		}
		return dirMatchesImport(path.Dir(canonicalGraphPath(node.FilePath)), importPath)
	})
}

// reachableCandidate returns the first candidate located in the caller's reachable directories.
func reachableCandidate(candidates []*basetypes.Node, dirs map[string]struct{}) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		if node.FilePath == "" {
			return false
		}
		_, ok := dirs[path.Dir(canonicalGraphPath(node.FilePath))]
		return ok
	})
}

// repositoryCandidate returns candidates in the same repository.
func repositoryCandidate(candidates []*basetypes.Node, callerRepo string) *basetypes.Node {
	return firstCandidate(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && (node.RepoPrefix == callerRepo || node.PkgName == callerRepo)
	})
}

// workspaceCandidate returns candidates in the same workspace and whether the workspace constraint is active.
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

// firstCallable returns the first callable node satisfying the condition.
func firstCallable(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && isCallableNode(candidate) && matches(candidate) {
			return candidate
		}
	}
	return nil
}

// firstCandidate returns the first candidate node satisfying the condition.
func firstCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	for _, candidate := range candidates {
		if candidate != nil && matches(candidate) {
			return candidate
		}
	}
	return nil
}

// rewriteResolvedTarget writes the structured resolution result.
func rewriteResolvedTarget(edge *basetypes.Edge, candidate *basetypes.Node, confidence float64) bool {
	if candidate == nil {
		return false
	}
	edge.To = candidate.ID
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginASTResolved
	return true
}

// rewriteTextTarget writes the fallback name match result and preserves candidate diagnostics.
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
