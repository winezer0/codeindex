package resolver

import (
	"path"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// receiverHasScopedAncestor checks a real type relation using canonical node IDs.
func receiverHasScopedAncestor(ctx *ResolverContext, edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) bool {
	if ctx == nil || edge == nil || candidate == nil {
		return false
	}
	owner := methodOwnerTypeNode(ctx, candidate)
	if owner == nil {
		// A strong receiver constraint may only use an actual owner node and
		// persisted type-relation path. Name-only ancestry is insufficient.
		return false
	}
	caller := ctx.nodeByID[edge.From]
	roots := typeCandidates(ctx.nodesByName[simpleTypeName(receiverType)])
	for _, root := range roots {
		if !receiverCallerScopeAllows(caller, root) || receiverTypePackageMismatch(receiverType, root) {
			continue
		}
		if scopedTypePathContains(ctx, root.ID, owner.ID, map[string]bool{}) {
			return true
		}
	}
	return false
}

// receiverCallerScopeAllows applies caller identity only when it is available.
func receiverCallerScopeAllows(caller, receiver *basetypes.Node) bool {
	if caller == nil {
		return true
	}
	if caller.ScopeID == "" && caller.RepoPrefix == "" && caller.PkgName == "" {
		return true
	}
	return receiverRelationScopeAllows(caller, receiver)
}

// scopedTypePathContains follows only same-scope type relation edges.
func scopedTypePathContains(ctx *ResolverContext, current, target string, seen map[string]bool) bool {
	if current == "" || seen[current] {
		return false
	}
	if current == target {
		return true
	}
	seen[current] = true
	for parent := range ctx.scopedTypeParents[current] {
		if !receiverRelationScopeAllows(ctx.nodeByID[current], ctx.nodeByID[parent]) {
			continue
		}
		if scopedTypePathContains(ctx, parent, target, seen) {
			return true
		}
	}
	return false
}

func receiverRelationScopeAllows(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	if left.ScopeID != "" || right.ScopeID != "" {
		return left.ScopeID != "" && left.ScopeID == right.ScopeID
	}
	if left.WorkspaceID != "" && right.WorkspaceID != "" && left.WorkspaceID != right.WorkspaceID {
		return false
	}
	if left.ProjectID != "" && right.ProjectID != "" && left.ProjectID != right.ProjectID {
		return false
	}
	if left.RepoPrefix != "" && right.RepoPrefix != "" && left.RepoPrefix != right.RepoPrefix {
		return false
	}
	return true
}

// receiverTypePackageMismatch rejects a candidate outside an explicit package.
func receiverTypePackageMismatch(receiverType string, candidate *basetypes.Node) bool {
	qualifier := qualifiedReceiverPackage(receiverType)
	if qualifier == "" || candidate == nil || candidate.PkgName == "" {
		return false
	}
	return candidate.PkgName != qualifier && !strings.HasSuffix(candidate.PkgName, "."+qualifier)
}

// receiverRelationLanguageAllows requires language evidence before using relations.
func receiverRelationLanguageAllows(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) bool {
	return receiverLanguage(ctx, edge, candidate) != ""
}

// receiverLanguage determines the strongest available language evidence.
func receiverLanguage(ctx *ResolverContext, edge *basetypes.Edge, candidate *basetypes.Node) string {
	language := edgeLanguage(edge)
	if language == "" && ctx != nil && edge != nil {
		if caller := ctx.nodeByID[edge.From]; caller != nil {
			language = caller.Language
		}
	}
	if language == "" && candidate != nil {
		language = candidate.Language
	}
	if language == "" && edge != nil {
		language = languageFromFilePath(edge.SourceFile)
	}
	return language
}

// languageFromFilePath infers a supported language from a source suffix.
func languageFromFilePath(filePath string) string {
	switch strings.ToLower(path.Ext(filePath)) {
	case ".go":
		return basetypes.LanguageGo
	case ".java":
		return basetypes.LanguageJava
	case ".kt", ".kts":
		return basetypes.LanguageKotlin
	}
	return ""
}
