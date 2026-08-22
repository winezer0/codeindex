package resolver

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

type reexportCandidate struct {
	node       *basetypes.Node
	confidence float64
}

func (r *Resolver) resolveReExportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	candidate := findReExportedCandidate(ctx, edge, imported, make(map[string]struct{}))
	if candidate.node == nil {
		return false
	}
	return resolveAliasCandidate(ctx, edge, candidate.node, candidate.confidence)
}

func findReExportedCandidate(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol, visited map[string]struct{}) reexportCandidate {
	if ctx == nil || edge == nil || imported.targetFileID == "" {
		return reexportCandidate{}
	}
	if _, ok := visited[imported.targetFileID]; ok {
		return reexportCandidate{}
	}
	visited[imported.targetFileID] = struct{}{}
	candidates := make(map[string]reexportCandidate)
	collectReExportedCandidates(ctx, edge, imported, visited, candidates)
	if len(candidates) != 1 {
		return reexportCandidate{}
	}
	for _, candidate := range candidates {
		return candidate
	}
	return reexportCandidate{}
}

func collectReExportedCandidates(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol, visited map[string]struct{}, candidates map[string]reexportCandidate) {
	for _, reexport := range ctx.reexportsByFile[imported.targetFileID] {
		if !reexportMatchesName(reexport, imported.name) {
			continue
		}
		targetFile := exactReExportTargetFile(ctx, reexport)
		if targetFile == nil {
			continue
		}
		name := reexportTargetName(reexport, imported.name)
		candidate := directImportedCandidate(ctx, edge, targetFile, name)
		if candidate.node != nil {
			candidates[candidate.node.ID] = candidate
			continue
		}
		if _, seen := visited[targetFile.ID]; seen {
			continue
		}
		visited[targetFile.ID] = struct{}{}
		nested := imported
		nested.name = name
		nested.targetFileID = targetFile.ID
		collectReExportedCandidates(ctx, edge, nested, visited, candidates)
	}
}

func directImportedCandidate(ctx *ResolverContext, edge *basetypes.Edge, targetFile *basetypes.Node, name string) reexportCandidate {
	candidates := ctx.nodesByName[name]
	if isTypeReferenceEdge(edge.Kind) {
		candidates = typeCandidates(candidates)
		if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
			return reexportCandidate{node: candidate, confidence: ConfidenceExactTarget}
		}
		return reexportCandidate{}
	}
	candidates = filterCallCandidates(ctx, edge, candidates, languageHint(edge, rCallerNode(ctx, edge)))
	candidates = filterCandidatesByEdgeTargetKind(edge, candidates)
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return reexportCandidate{node: candidate, confidence: ConfidenceExactTarget}
	}
	return reexportCandidate{}
}

func rCallerNode(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	return ctx.nodeByID[edge.From]
}

func reexportMatchesName(edge *basetypes.Edge, exported string) bool {
	if edge == nil {
		return false
	}
	alias := strings.TrimSpace(edge.Alias)
	return alias == "*" || alias == exported
}

func reexportTargetName(edge *basetypes.Edge, fallback string) string {
	if edge == nil {
		return fallback
	}
	target := basetypes.ParseToNode(edge.To)
	if edge.Meta != nil {
		if name, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && strings.TrimSpace(name) != "" {
			name = strings.TrimSpace(name)
			if name != "*" {
				return name
			}
		}
	}
	if target.Name == "*" {
		if strings.TrimSpace(edge.Alias) != "" && edge.Alias != "*" {
			return "*"
		}
		return fallback
	}
	if strings.TrimSpace(target.Name) != "" && target.Name != "*" {
		return target.Name
	}
	return fallback
}

func exactReExportTargetFile(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	target := basetypes.ParseToNode(edge.To)
	importPath := strings.TrimSpace(target.PkgName)
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && strings.TrimSpace(value) != "" {
			importPath = strings.TrimSpace(value)
		}
	}
	if importPath == "" {
		return nil
	}
	if !strings.HasPrefix(importPath, ".") {
		return nil
	}
	base := canonicalGraphPath(importPath)
	if strings.HasPrefix(base, ".") {
		base = canonicalGraphPath(path.Join(path.Dir(canonicalGraphPath(edge.SourceFile)), base))
	}
	paths := []string{base}
	for _, extension := range []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"} {
		paths = append(paths, base+extension, path.Join(base, "index"+extension))
	}
	seen := make(map[string]struct{})
	var matched *basetypes.Node
	for _, candidatePath := range paths {
		candidate := ctx.fileByPath[canonicalGraphPath(candidatePath)]
		if candidate == nil {
			continue
		}
		if _, ok := seen[candidate.ID]; ok {
			continue
		}
		seen[candidate.ID] = struct{}{}
		if matched != nil && matched.ID != candidate.ID {
			return nil
		}
		matched = candidate
	}
	if matched != nil {
		return matched
	}
	if files := ctx.dirIndex[base]; len(files) == 1 {
		return files[0]
	}
	return nil
}
