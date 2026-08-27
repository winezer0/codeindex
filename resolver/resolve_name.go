package resolver

import (
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// resolveByName resolves names by repository, reachable directory, and workspace tier.
func (r *Resolver) resolveByName(ctx *ResolverContext, request resolution.Request, target string) bool {
	edge := request.Edge
	if edge != nil && edge.Kind == basetypes.EdgeCalls && edgeReceiverType(edge) != "" && !receiverTypeIsInterface(ctx, edge) {
		return false
	}
	candidates := append([]*basetypes.Node(nil), ctx.nodesByName[target]...)
	caller := request.Caller
	candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, caller))
	if len(candidates) == 0 {
		return false
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].ID < candidates[j].ID })
	callerRepo := request.Scope.PackageName
	if candidate := firstCallable(candidates, func(node *basetypes.Node) bool {
		return callerRepo != "" && pkgName(node) == callerRepo
	}); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "repository", "resolve_by_name_repository", "", target)
	}
	callerFile := canonicalGraphPath(callerFilePath(caller, edge))
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[callerFile]); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "reachable_path", "resolve_by_name_reachable_path", "", target)
	}
	if candidate, scoped := r.workspaceCandidate(request, candidates, true); scoped {
		if candidate == nil {
			return false
		}
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "workspace", "resolve_by_name_workspace", "", target)
	}
	candidate := firstCallable(candidates, func(*basetypes.Node) bool { return true })
	if candidate == nil {
		return false
	}
	return annotateCandidateEvidence(edge, candidates, "name", "resolve_by_name_fallback", "", target)
}

// resolveImportedCall resolves calls by structured import, reachable directory, and repository tier.
func (r *Resolver) resolveImportedCall(ctx *ResolverContext, request resolution.Request) (bool, error) {
	edge := request.Edge
	target := request.Target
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
	if edge.Kind == basetypes.EdgeCalls && receiverConstraintModeFor(ctx, edge) != receiverConstraintInactive {
		request.Target = target
		resolved, err := r.resolveReceiverCall(ctx, request, methodName)
		if err != nil {
			return false, err
		}
		if resolved {
			return true, nil
		}
		return r.resolveUnmatchedReceiverCall(ctx, edge, target, methodName)
	}
	caller := request.Caller
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[methodName], languageHint(edge, caller))
	if target.Language == basetypes.LanguageGo {
		candidates = filterCandidatesByTargetKind(candidates, target.NodeKind)
	}
	if len(candidates) == 0 {
		return r.resolveUnmatchedImportedSymbol(ctx, edge, target, importedSymbol{
			name: methodName, importPath: target.PkgName, moduleClass: edge.TargetModuleClass,
		}), nil
	}
	callerRepo := request.Scope.PackageName
	if candidate := importedPathCandidate(candidates, caller, target.PkgName); candidate != nil {
		return rewriteResolvedTarget(ctx, edge, candidate), nil
	}
	if candidate := reachableCandidate(candidates, ctx.reachableDirsByFile[canonicalGraphPath(callerFilePath(caller, edge))]); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "reachable_path", "resolve_imported_call_reachable_path", target.PkgName, methodName), nil
	}
	if candidate := repositoryCandidate(candidates, callerRepo); candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "repository", "resolve_imported_call_repo_fallback", target.PkgName, methodName), nil
	}
	if candidate, scoped := r.workspaceCandidate(request, candidates, true); scoped && candidate != nil {
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "workspace", "resolve_imported_call_workspace", target.PkgName, methodName), nil
	}
	if candidate, scoped := r.workspaceCandidate(request, candidates, false); scoped {
		if candidate == nil {
			return false, nil
		}
		return annotateCandidateEvidence(edge, []*basetypes.Node{candidate}, "workspace", "resolve_imported_call_workspace_fallback", target.PkgName, methodName), nil
	}
	return annotateCandidateEvidence(edge, candidates, "name_or_path", "resolve_imported_call_fallback", target.PkgName, methodName), nil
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

// importedPathCandidate returns the unique candidate whose physical module path matches the import path.
func importedPathCandidate(candidates []*basetypes.Node, caller *basetypes.Node, importPath string) *basetypes.Node {
	matched := make([]*basetypes.Node, 0, len(candidates))
	for _, node := range candidates {
		if node == nil || node.FilePath == "" || !sameImportScope(caller, node) {
			continue
		}
		candidatePath := canonicalGraphPath(node.FilePath)
		if candidateMatchesImportPath(candidatePath, node.RepoPrefix, importPath) {
			matched = append(matched, node)
		}
	}
	if len(matched) == 1 {
		return matched[0]
	}
	return nil
}

func sameImportScope(caller, candidate *basetypes.Node) bool {
	if caller == nil || candidate == nil {
		return true
	}
	if caller.WorkspaceID != "" && candidate.WorkspaceID != "" && caller.WorkspaceID != candidate.WorkspaceID {
		return false
	}
	if caller.ProjectID != "" && candidate.ProjectID != "" && caller.ProjectID != candidate.ProjectID {
		return false
	}
	return caller.RepoPrefix == "" || candidate.RepoPrefix == "" || caller.RepoPrefix == candidate.RepoPrefix
}

func moduleFileMatchesImport(candidatePath, importPath string) bool {
	candidatePath = strings.TrimPrefix(canonicalGraphPath(candidatePath), "./")
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	if candidatePath == "" || importPath == "" {
		return false
	}
	withoutExt := strings.TrimSuffix(candidatePath, path.Ext(candidatePath))
	return withoutExt == importPath
}

func candidateMatchesImportPath(candidatePath, repoPrefix, importPath string) bool {
	if dirMatchesImport(path.Dir(candidatePath), importPath) || moduleFileMatchesImport(candidatePath, importPath) {
		return true
	}
	modulePath := repoModulePath(repoPrefix)
	if modulePath == "" || !strings.HasPrefix(importPath, modulePath+"/") {
		return false
	}
	relative := strings.TrimPrefix(importPath, modulePath+"/")
	return dirMatchesImport(path.Dir(candidatePath), relative) || moduleFileMatchesImport(candidatePath, relative)
}

func repoModulePath(repoPrefix string) string {
	if index := strings.IndexByte(repoPrefix, '|'); index >= 0 {
		repoPrefix = repoPrefix[:index]
	}
	return strings.TrimSuffix(strings.TrimSpace(repoPrefix), "/")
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
func (r *Resolver) workspaceCandidate(request resolution.Request, candidates []*basetypes.Node, excludeCaller bool) (*basetypes.Node, bool) {
	callerRepo := request.Scope.PackageName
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
func rewriteResolvedTarget(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	queueResolverRetarget(ctx, edge, candidate.ID)
	if edge.To != candidate.ID {
		return false
	}
	return applyResolvedDecision(edge, candidate, basetypes.EvidenceModuleBinding, basetypes.OriginASTResolved, "resolved_target")
}
