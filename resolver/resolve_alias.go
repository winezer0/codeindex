package resolver

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// resolveImportedSymbol resolves an alias symbol by the import edge's exact target file or structured import path.
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	if isTypeReferenceEdge(edge.Kind) {
		candidates := typeCandidates(ctx.nodesByName[imported.name])
		if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate, ConfidenceExactTarget)
		}
		if candidate := uniqueTypeCandidateInDirectory(candidates, targetFile); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate, ConfidenceImportPath)
		}
		if basetypes.IsExternalSource(imported.source) || imported.importPath == "" {
			return false
		}
		if candidate := uniqueImportPathTypeCandidate(candidates, imported.importPath); candidate != nil {
			return resolveAliasCandidate(ctx, edge, candidate, ConfidenceImportPath)
		}
		if r.resolveReExportedSymbol(ctx, edge, imported) {
			return true
		}
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate, ConfidenceExactTarget)
	}
	if candidate := uniqueCandidateInDirectory(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate, ConfidenceImportPath)
	}
	if basetypes.IsExternalSource(imported.source) || imported.importPath == "" {
		return false
	}
	if candidate := uniqueImportPathCandidate(candidates, imported.importPath); candidate != nil {
		return resolveAliasCandidate(ctx, edge, candidate, ConfidenceImportPath)
	}
	if r.resolveReExportedSymbol(ctx, edge, imported) {
		return true
	}
	annotateCandidateEvidence(edge, candidates, "import_path_or_basename", ConfidenceGlobalFallback, "resolve_import_alias_weak_path", imported.importPath, imported.name)
	return false
}

// filterCandidatesByEdgeTargetKind preserves the parser's callable kind when
// an import alias is resolved before the structured target path is considered.
func filterCandidatesByEdgeTargetKind(edge *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return candidates
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return candidates
	}
	if target.PkgName == "" && !hasExactImportEvidence(edge) {
		return candidates
	}
	return filterCandidatesByTargetKind(candidates, target.NodeKind)
}

func hasExactImportEvidence(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	confidence, _ := edge.Meta[basetypes.MetaBindingConfidence].(string)
	if confidence == basetypes.ImportBindingConfidenceExact {
		return true
	}
	path, _ := edge.Meta[basetypes.MetaImportPath].(string)
	return strings.TrimSpace(path) != ""
}

func (r *Resolver) resolveImportedFileCall(ctx *ResolverContext, edge *basetypes.Edge, name string) bool {
	if ctx == nil || edge == nil || name == "" {
		return false
	}
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[name], languageHint(edge, r.callerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	var matched *basetypes.Node
	for _, imported := range ctx.importAliasesByFile[ctx.importBindingFileKeyForEdge(edge)] {
		if imported.targetFileID == "" {
			continue
		}
		candidate := uniqueCandidateInFile(candidates, ctx.nodeByID[imported.targetFileID])
		if candidate == nil {
			continue
		}
		if matched != nil && matched.ID != candidate.ID {
			return false
		}
		matched = candidate
	}
	if matched == nil {
		return false
	}
	return resolveAliasCandidate(ctx, edge, matched, ConfidenceExactTarget)
}

// isTypeReferenceEdge identifies edges whose imported target must be a type,
// rather than a callable symbol. Dynamic-language constructors commonly arrive
// through require/import aliases and need the same exact-file binding rules.
func isTypeReferenceEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeInstantiates, basetypes.EdgeTypedAs, basetypes.EdgeExtends, basetypes.EdgeImplements:
		return true
	default:
		return false
	}
}

func typeCandidates(candidates []*basetypes.Node) []*basetypes.Node {
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || (candidate.Kind != basetypes.KindType && candidate.Kind != basetypes.KindInterface) {
			continue
		}
		filtered = append(filtered, candidate)
	}
	return filtered
}

// uniqueCandidateInDirectory resolves package-qualified symbols when the
// import edge points to one representative file in a multi-file package.
func uniqueCandidateInDirectory(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	targetDir := path.Dir(canonicalGraphPath(targetFile.FilePath))
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return path.Dir(canonicalGraphPath(candidate.FilePath)) == targetDir
	})
}

// uniqueCandidateInFile returns the unique callable candidate within the authoritative target file.
func uniqueCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(targetFile.FilePath)
	})
}

// uniqueImportPathCandidate accepts only exact module-file or module-directory matches.
func uniqueImportPathCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	fileExact := callableCandidates(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidatePath == importPath || strings.HasSuffix(candidatePath, "/"+importPath)
	})
	if len(fileExact) == 1 {
		return fileExact[0]
	}
	if len(fileExact) > 1 {
		return nil
	}
	exact := callableCandidates(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidateMatchesImportPath(candidatePath, candidate.RepoPrefix, importPath)
	})
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) > 1 {
		return nil
	}
	return nil
}

// uniqueCallableCandidate returns the candidate when the match result is unique; does not resolve on ambiguity.
func uniqueCallableCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := callableCandidates(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}

func uniqueTypeCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueTypeCandidate(candidates, func(candidate *basetypes.Node) bool {
		return canonicalGraphPath(candidate.FilePath) == canonicalGraphPath(targetFile.FilePath)
	})
}

func uniqueTypeCandidateInDirectory(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	targetDir := path.Dir(canonicalGraphPath(targetFile.FilePath))
	return uniqueTypeCandidate(candidates, func(candidate *basetypes.Node) bool {
		return path.Dir(canonicalGraphPath(candidate.FilePath)) == targetDir
	})
}

func uniqueImportPathTypeCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
	importPath = strings.TrimPrefix(canonicalGraphPath(importPath), "./")
	fileExact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidatePath == importPath || strings.HasSuffix(candidatePath, "/"+importPath)
	})
	if len(fileExact) == 1 {
		return fileExact[0]
	}
	if len(fileExact) > 1 {
		return nil
	}
	exact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		candidatePath := canonicalGraphPath(candidate.FilePath)
		return candidateMatchesImportPath(candidatePath, candidate.RepoPrefix, importPath)
	})
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) > 1 {
		return nil
	}
	return nil
}

func uniqueTypeCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := typeCandidatesMatching(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}

func typeCandidatesMatching(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) []*basetypes.Node {
	filtered := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range typeCandidates(candidates) {
		if matches(candidate) {
			filtered = append(filtered, candidate)
		}
	}
	return filtered
}

// callableCandidates returns callable candidates satisfying the constraint.
func callableCandidates(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) []*basetypes.Node {
	matched := make([]*basetypes.Node, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate == nil || !isCallableNode(candidate) || !matches(candidate) {
			continue
		}
		matched = append(matched, candidate)
	}
	return matched
}

// isCallableNode checks whether the node can serve as a call relationship target.
func isCallableNode(candidate *basetypes.Node) bool {
	return candidate.Kind == basetypes.KindFunction || candidate.Kind == basetypes.KindMethod
}

// resolveAliasCandidate writes the unique alias candidate into the call edge.
func resolveAliasCandidate(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node, confidence float64) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	queueResolverRetarget(ctx, edge, candidate.ID)
	if edge.To != candidate.ID {
		return false
	}
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginASTResolved
	return true
}

// resolveUnmatchedImportedSymbol preserves the authoritative import alias to avoid falling back to a local same-name symbol.
func (r *Resolver) resolveUnmatchedImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, target basetypes.ToNode, imported importedSymbol) bool {
	target.Name = imported.name
	if target.Method != "" {
		target.Method = imported.name
	}
	if imported.importPath != "" {
		target.PkgName = imported.importPath
	}
	if basetypes.IsExternalSource(imported.source) {
		target.IsResolved = false
		target.ID = ""
		queueResolverRetarget(ctx, edge, target.ToNodeID())
		edge.Source = basetypes.NormalizeImportSource(imported.source)
		edge.Confidence = ConfidenceDynamicFallback
		edge.Origin = basetypes.OriginASTInferred
		candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
		annotateCandidateEvidence(edge, candidates, "import_path", ConfidenceDynamicFallback, "resolve_imported_external_unresolved", imported.importPath, imported.name)
		return true
	}
	return r.resolveSyntheticUnresolved(ctx, edge, target, imported.name)
}
