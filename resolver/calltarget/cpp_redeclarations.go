package calltarget

import (
	"github.com/winezer0/parser/basetypes"
)

// cppSameDeclaredOwner recognizes an out-of-line member's exact included class across file units.
func cppSameDeclaredOwner(ctx *ResolverContext, caller, candidate *basetypes.Node) bool {
	if ctx == nil || caller == nil || candidate == nil || caller.Kind != basetypes.KindMethod || candidate.Kind != basetypes.KindMethod {
		return false
	}
	qualified, _ := caller.Meta[basetypes.MetaCPPOutOfLine].(bool)
	return qualified && caller.Language == basetypes.LanguageCpp && candidate.Language == basetypes.LanguageCpp && caller.ScopeID != "" && caller.ScopeID == candidate.ScopeID && caller.ProjectID == candidate.ProjectID && caller.WorkspaceID == candidate.WorkspaceID && caller.RepoPrefix == candidate.RepoPrefix && caller.TypeName != "" && caller.TypeName == candidate.TypeName && cppDefinitionSeesDeclaration(ctx, caller, candidate)
}

// cppSameCallable proves a supported member identity without weak type normalization.
func cppSameCallable(a, b *basetypes.Node) bool {
	if a == nil || b == nil || a.Language != basetypes.LanguageCpp || b.Language != basetypes.LanguageCpp || a.Kind != basetypes.KindMethod || b.Kind != basetypes.KindMethod {
		return false
	}
	shape, _ := a.Meta[basetypes.MetaCPPCallableIdentity].(string)
	other, _ := b.Meta[basetypes.MetaCPPCallableIdentity].(string)
	return shape != "" && shape == other && cppNominalDeclarationProven(a, b) && a.ScopeID != "" && a.ScopeID == b.ScopeID && a.ProjectID == b.ProjectID && a.WorkspaceID == b.WorkspaceID && a.RepoPrefix == b.RepoPrefix && a.TypeName != "" && a.TypeName == b.TypeName && a.QualName != "" && a.QualName == b.QualName
}

// cppNominalDeclarationProven requires the supporting declaration to prove every named signature type.
func cppNominalDeclarationProven(a, b *basetypes.Node) bool {
	if a.Meta[basetypes.MetaCPPNominalTypes] == nil && b.Meta[basetypes.MetaCPPNominalTypes] == nil {
		return true
	}
	declaration := a
	if cppDefinition(a) {
		declaration = b
	}
	proven, _ := declaration.Meta[basetypes.MetaCPPNominalTypesProven].(bool)
	return !cppDefinition(declaration) && proven
}

// cppDefinition reports an explicit parser body fact, excluding legacy or unsupported facts.
func cppDefinition(node *basetypes.Node) bool {
	value, _ := node.Meta[basetypes.MetaCPPDefinition].(bool)
	return value
}

// cppDefinitionSeesDeclaration requires the defining file to include the declaration's exact unit.
func cppDefinitionSeesDeclaration(ctx *ResolverContext, definition, declaration *basetypes.Node) bool {
	key := importBindingFileKey{scopeID: definition.ScopeID, filePath: canonicalGraphPath(definition.FilePath)}
	return cppFileSeesDeclaration(ctx, key, definition.StartLine, declaration)
}

// cppRedeclarationVisible admits explicit supported AST declarations as candidates when lookup is incomplete.
func cppRedeclarationVisible(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) bool {
	if cppSourceDeclarationProven(ctx, edge, node) {
		return true
	}
	if ctx == nil || node == nil || !cppLexicalBlocked(ctx, edge, node.Name) {
		return false
	}
	caller := ctx.nodeByID[edge.From]
	shape, _ := node.Meta[basetypes.MetaCPPCallableIdentity].(string)
	if caller == nil || caller.ScopeID != node.ScopeID || shape == "" {
		return false
	}
	return cppFileSeesDeclaration(ctx, ctx.importBindingFileKeyForEdge(edge), edge.Line, node)
}

// cppUniqueDefinition refuses to equate multiple bodies even when their signature spellings match.
func cppUniqueDefinition(ctx *ResolverContext, declaration *basetypes.Node) *basetypes.Node {
	if ctx == nil {
		return nil
	}
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[declaration.Name] {
		if !cppSameCallable(declaration, node) || !cppDefinition(node) {
			continue
		}
		if found != nil && found.ID != node.ID {
			return nil
		}
		found = node
	}
	if found == nil || !cppDefinitionSeesDeclaration(ctx, found, declaration) {
		return nil
	}
	return found
}

// cppCallDeclaration selects a real call-visible declaration supporting the unique definition.
func cppCallDeclaration(ctx *ResolverContext, edge *basetypes.Edge, definition *basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || definition == nil || !cppDefinition(definition) {
		return nil
	}
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[definition.Name] {
		flag, explicit := node.Meta[basetypes.MetaCPPDefinition].(bool)
		if !explicit || flag || !cppSameCallable(node, definition) || !cppRedeclarationVisible(ctx, edge, node) {
			continue
		}
		if canonicalGraphPath(node.FilePath) == canonicalGraphPath(edge.SourceFile) && (node.EndLine > edge.Line || node.EndLine == edge.Line && node.EndCol > edge.SourceCol) {
			continue
		}
		if cppUniqueDefinition(ctx, node) != definition {
			continue
		}
		// Conflicting or repeated declarations require richer redeclaration evidence.
		if found != nil && found.ID != node.ID {
			return nil
		}
		found = node
	}
	return found
}

// cppCallableCandidates represents a proven declaration/body pair once, retaining both source nodes in the graph.
func cppCallableCandidates(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	seen := map[string]bool{}
	for _, node := range candidates {
		if node == nil {
			continue
		}
		if !cppDefinition(node) && cppRedeclarationVisible(ctx, edge, node) {
			if definition := cppUniqueDefinition(ctx, node); definition != nil && cppCallDeclaration(ctx, edge, definition) != nil {
				node = definition
			}
		}
		if !seen[node.ID] {
			seen[node.ID] = true
			result = append(result, node)
		}
	}
	return result
}

// cppCandidateArity derives applicability from call-visible declarations without mutating stored arity.
func cppCandidateArity(ctx *ResolverContext, edge *basetypes.Edge, node *basetypes.Node) (basetypes.ArityRange, bool) {
	value, known := declarationArity(ctx, node)
	if node.Language != basetypes.LanguageCpp || !known {
		return value, known
	}
	if declaration := cppCallDeclaration(ctx, edge, node); declaration != nil {
		if arity, ok := declarationArity(ctx, declaration); ok && arity.Min < value.Min {
			value.Min = arity.Min
		}
	}
	return value, known
}
