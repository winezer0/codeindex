package resolver

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// resolveImportedSymbol resolves an alias symbol by the import edge's exact target file or structured import path.
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(edge, candidate, ConfidenceExactTarget)
	}
	if candidate := uniqueCandidateInDirectory(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(edge, candidate, ConfidenceImportPath)
	}
	if basetypes.IsExternalSource(imported.source) || imported.importPath == "" {
		return false
	}
	if candidate := uniqueImportPathCandidate(candidates, imported.importPath); candidate != nil {
		return resolveAliasCandidate(edge, candidate, ConfidenceImportPath)
	}
	return false
}

// uniqueCandidateInDirectory resolves package-qualified symbols when the
// import edge points to one representative file in a multi-file package.
func uniqueCandidateInDirectory(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	targetDir := filepath.ToSlash(filepath.Dir(targetFile.FilePath))
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return filepath.ToSlash(filepath.Dir(candidate.FilePath)) == targetDir
	})
}

// uniqueCandidateInFile returns the unique callable candidate within the authoritative target file.
func uniqueCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return candidate.FilePath == targetFile.FilePath
	})
}

// uniqueImportPathCandidate prefers directory-exact match, falling back only when the basename candidate is unique.
func uniqueImportPathCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
	exact := callableCandidates(candidates, func(candidate *basetypes.Node) bool {
		return dirMatchesImport(filepath.ToSlash(filepath.Dir(candidate.FilePath)), importPath)
	})
	if len(exact) == 1 {
		return exact[0]
	}
	if len(exact) > 1 {
		return nil
	}
	base := lastPathComp(filepath.ToSlash(importPath))
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		name := strings.TrimSuffix(filepath.Base(candidate.FilePath), filepath.Ext(candidate.FilePath))
		return name == base
	})
}

// uniqueCallableCandidate returns the candidate when the match result is unique; does not resolve on ambiguity.
func uniqueCallableCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := callableCandidates(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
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
func resolveAliasCandidate(edge *basetypes.Edge, candidate *basetypes.Node, confidence float64) bool {
	edge.To = candidate.ID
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
		target.IsResolved = true
		target.ID = ""
		edge.To = target.ToNodeID()
		edge.Source = basetypes.NormalizeImportSource(imported.source)
		edge.Confidence = ConfidenceRepositoryFallback
		edge.Origin = basetypes.OriginASTInferred
		return true
	}
	return r.resolveSyntheticUnresolved(ctx, edge, target, imported.name)
}
