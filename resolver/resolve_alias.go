package resolver

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// resolveImportedSymbol 按导入边的精确目标文件或结构化 import path 解析别名符号。
func (r *Resolver) resolveImportedSymbol(ctx *ResolverContext, edge *basetypes.Edge, imported importedSymbol) bool {
	targetFile := ctx.nodeByID[imported.targetFileID]
	candidates := filterCallCandidates(ctx, edge, ctx.nodesByName[imported.name], languageHint(edge, r.callerNode(ctx, edge)))
	if candidate := uniqueCandidateInFile(candidates, targetFile); candidate != nil {
		return resolveAliasCandidate(edge, candidate, ConfidenceExactTarget)
	}
	if basetypes.IsExternalSource(imported.source) || imported.importPath == "" {
		return false
	}
	if candidate := uniqueImportPathCandidate(candidates, imported.importPath); candidate != nil {
		return resolveAliasCandidate(edge, candidate, ConfidenceImportPath)
	}
	return false
}

// uniqueCandidateInFile 返回权威目标文件内的唯一可调用候选。
func uniqueCandidateInFile(candidates []*basetypes.Node, targetFile *basetypes.Node) *basetypes.Node {
	if targetFile == nil || targetFile.FilePath == "" {
		return nil
	}
	return uniqueCallableCandidate(candidates, func(candidate *basetypes.Node) bool {
		return candidate.FilePath == targetFile.FilePath
	})
}

// uniqueImportPathCandidate 优先返回目录精确匹配，仅在 basename 候选唯一时降级。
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

// uniqueCallableCandidate 在匹配结果唯一时返回候选，歧义时不解析。
func uniqueCallableCandidate(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	matched := callableCandidates(candidates, matches)
	if len(matched) != 1 {
		return nil
	}
	return matched[0]
}

// callableCandidates 返回满足约束的可调用候选。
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

// isCallableNode 判断节点是否可作为调用关系目标。
func isCallableNode(candidate *basetypes.Node) bool {
	return candidate.Kind == basetypes.KindFunction || candidate.Kind == basetypes.KindMethod
}

// resolveAliasCandidate 将唯一 alias 候选写入调用边。
func resolveAliasCandidate(edge *basetypes.Edge, candidate *basetypes.Node, confidence float64) bool {
	edge.To = candidate.ID
	edge.Confidence = confidence
	edge.Origin = basetypes.OriginASTResolved
	return true
}

// resolveUnmatchedImportedSymbol 保留权威 import alias，避免回退到本地同名符号。
func (r *Resolver) resolveUnmatchedImportedSymbol(edge *basetypes.Edge, target basetypes.ToNode, imported importedSymbol) bool {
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
	return r.resolveSyntheticUnresolved(edge, target, imported.name)
}
