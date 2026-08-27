package resolver

import (
	"path"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

type methodSetRelation struct {
	targetID string
	pointer  bool
}

// buildMethodSetIndex records Go embedding with concrete type-node identities.
func (ctx *ResolverContext) buildMethodSetIndex(g graph_store.ContextReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if !promotesMethods(edge) {
			continue
		}
		child := ctx.nodeByID[edge.From]
		if !isMethodSetTypeNode(child) {
			continue
		}
		parent := resolveCompositionTargetNode(ctx, edge)
		if parent == nil || parent.ID == child.ID {
			continue
		}
		relation := methodSetRelation{targetID: parent.ID, pointer: embeddedPointer(edge)}
		ctx.methodSetParents[child.ID] = appendUniqueMethodSetRelation(ctx.methodSetParents[child.ID], relation)
	}
	for childID := range ctx.methodSetParents {
		sort.SliceStable(ctx.methodSetParents[childID], func(i, j int) bool {
			left, right := ctx.methodSetParents[childID][i], ctx.methodSetParents[childID][j]
			if left.targetID != right.targetID {
				return left.targetID < right.targetID
			}
			return !left.pointer && right.pointer
		})
	}
	return nil
}

// resolveCompositionTargetNode resolves the new EdgeComposes target schema for all consumers.
func resolveCompositionTargetNode(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	if target := ctx.nodeByID[edge.To]; isMethodSetTypeNode(target) {
		return target
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	rawName := target.TypeName
	if rawName == "" {
		rawName = target.Name
	}
	if target.PkgName != "" && qualifiedReceiverPackage(rawName) == "" {
		rawName = target.PkgName + "." + rawName
	}
	return methodSetTypeNode(ctx, edge, rawName, ctx.nodeByID[edge.From])
}

func compositionTargetFailureReason(ctx *ResolverContext, edge *basetypes.Edge) string {
	if ctx == nil || edge == nil {
		return basetypes.ResolverReasonCompositionTargetUnresolved
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	rawName := target.TypeName
	if rawName == "" {
		rawName = target.Name
	}
	rawName = strings.TrimLeft(strings.TrimSpace(rawName), "*")
	name := simpleTypeName(rawName)
	if name == "" {
		return basetypes.ResolverReasonCompositionTargetUnresolved
	}
	if target.PkgName != "" && qualifiedReceiverPackage(rawName) == "" {
		rawName = target.PkgName + "." + rawName
	}
	if qualifier := qualifiedReceiverPackage(rawName); qualifier != "" {
		if _, ok := ctx.importedSymbolForEdge(edge, qualifier); !ok {
			return basetypes.ResolverReasonCompositionTargetUnresolved
		}
	}
	if len(typeCandidates(ctx.nodesByName[name])) > 1 {
		return basetypes.ResolverReasonCompositionTargetAmbiguous
	}
	return basetypes.ResolverReasonCompositionTargetUnresolved
}

func compositionTargetCandidates(ctx *ResolverContext, edge *basetypes.Edge) []*basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	name := target.TypeName
	if name == "" {
		name = target.Name
	}
	return typeCandidates(ctx.nodesByName[simpleTypeName(strings.TrimLeft(strings.TrimSpace(name), "*"))])
}

func annotateCompositionTargetFailure(edge *basetypes.Edge, reason string, candidates []*basetypes.Node) {
	if edge == nil {
		return
	}
	if edge.Meta == nil {
		edge.Meta = map[string]any{}
	}
	edge.Meta[basetypes.MetaResolverReason] = reason
	if len(candidates) == 0 {
		return
	}
	inputs := make([]resolution.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && candidate.ID != "" {
			inputs = append(inputs, resolution.Candidate{
				Node: candidate, MatchType: "method_set", Reason: reason,
			})
		}
	}
	resolution.CandidateDecision(inputs, basetypes.EvidenceReceiverType|basetypes.EvidenceTypeInference, basetypes.OriginASTInferred, reason).Apply(edge)
	edge.Meta[basetypes.MetaResolverReason] = reason
}

func methodSetTypeNode(ctx *ResolverContext, edge *basetypes.Edge, rawName string, namespace *basetypes.Node) *basetypes.Node {
	rawName = strings.TrimLeft(strings.TrimSpace(rawName), "*")
	name := simpleTypeName(rawName)
	if name == "" {
		return nil
	}
	candidates := typeCandidates(ctx.nodesByName[name])
	if candidate := uniqueCandidateIDTypeNode(ctx, edge, candidates); candidate != nil {
		return candidate
	}
	if qualifier := qualifiedReceiverPackage(rawName); qualifier != "" {
		imported, ok := ctx.importedSymbolForEdge(edge, qualifier)
		if !ok {
			return nil
		}
		return importedMethodSetTypeNode(ctx, candidates, imported)
	}
	return uniqueMethodSetTypeNode(candidates, func(candidate *basetypes.Node) bool {
		return sameMethodSetNamespace(namespace, candidate)
	})
}

func uniqueCandidateIDTypeNode(ctx *ResolverContext, edge *basetypes.Edge, candidates []*basetypes.Node) *basetypes.Node {
	if ctx == nil || edge == nil || edge.Meta == nil {
		return nil
	}
	ids, ok := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if !ok || len(ids) != 1 {
		return nil
	}
	for _, candidate := range candidates {
		if candidate != nil && candidate.ID == ids[0] {
			return candidate
		}
	}
	return nil
}

func importedMethodSetTypeNode(ctx *ResolverContext, candidates []*basetypes.Node, imported importedSymbol) *basetypes.Node {
	targetFile := ctx.nodeByID[imported.targetFileID]
	if candidate := uniqueTypeCandidateInFile(candidates, targetFile); candidate != nil {
		return candidate
	}
	if candidate := uniqueTypeCandidateInDirectory(candidates, targetFile); candidate != nil {
		return candidate
	}
	if imported.importPath == "" {
		return nil
	}
	if candidate := uniqueStrictImportPathTypeCandidate(candidates, imported.importPath); candidate != nil {
		return candidate
	}
	return nil
}

func uniqueStrictImportPathTypeCandidate(candidates []*basetypes.Node, importPath string) *basetypes.Node {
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
	directoryExact := typeCandidatesMatching(candidates, func(candidate *basetypes.Node) bool {
		return dirMatchesImport(path.Dir(canonicalGraphPath(candidate.FilePath)), importPath)
	})
	if len(directoryExact) == 1 {
		return directoryExact[0]
	}
	return nil
}

func methodOwnerTypeNode(ctx *ResolverContext, method *basetypes.Node) *basetypes.Node {
	if ctx == nil || method == nil {
		return nil
	}
	return uniqueMethodSetTypeNode(typeCandidates(ctx.nodesByName[simpleTypeName(method.TypeName)]), func(candidate *basetypes.Node) bool {
		return sameMethodSetNamespace(method, candidate)
	})
}

func uniqueMethodSetTypeNode(candidates []*basetypes.Node, matches func(*basetypes.Node) bool) *basetypes.Node {
	var result *basetypes.Node
	for _, candidate := range candidates {
		if !isMethodSetTypeNode(candidate) || !matches(candidate) {
			continue
		}
		if result != nil && result.ID != candidate.ID {
			return nil
		}
		result = candidate
	}
	return result
}

func sameMethodSetNamespace(left, right *basetypes.Node) bool {
	if left == nil || right == nil {
		return false
	}
	if left.ScopeID != "" || right.ScopeID != "" {
		if left.ScopeID == "" || right.ScopeID == "" || left.ScopeID != right.ScopeID {
			return false
		}
	}
	if left.RepoPrefix != "" || right.RepoPrefix != "" {
		if left.RepoPrefix == "" || right.RepoPrefix == "" || left.RepoPrefix != right.RepoPrefix {
			return false
		}
	}
	if left.PkgName != "" || right.PkgName != "" {
		return left.PkgName != "" && right.PkgName != "" && left.PkgName == right.PkgName
	}
	return path.Dir(canonicalGraphPath(left.FilePath)) == path.Dir(canonicalGraphPath(right.FilePath))
}

func isMethodSetTypeNode(node *basetypes.Node) bool {
	return node != nil && (node.Kind == basetypes.KindType || node.Kind == basetypes.KindInterface)
}

func promotesMethods(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeComposes || edge.Meta == nil {
		return false
	}
	kind, _ := edge.Meta[basetypes.MetaCompositionKind].(string)
	promotes, _ := edge.Meta[basetypes.MetaPromotesMethods].(bool)
	_, hasPointerMetadata := edge.Meta[basetypes.MetaEmbeddedPointer]
	return kind == basetypes.CompositionKindEmbedded && promotes && hasPointerMetadata
}

func embeddedPointer(edge *basetypes.Edge) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	pointer, _ := edge.Meta[basetypes.MetaEmbeddedPointer].(bool)
	return pointer
}

func appendUniqueMethodSetRelation(relations []methodSetRelation, relation methodSetRelation) []methodSetRelation {
	for _, existing := range relations {
		if existing == relation {
			return relations
		}
	}
	return append(relations, relation)
}

// promotedMethodDepth returns the shortest valid Go embedding path.
func (ctx *ResolverContext) promotedMethodDepth(edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) (int, bool) {
	owner := methodOwnerTypeNode(ctx, candidate)
	if owner == nil {
		return 0, false
	}
	rawReceiver := receiverType
	if edge != nil && edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaReceiverType].(string); ok && value != "" {
			rawReceiver = value
		}
	}
	root := methodSetTypeNode(ctx, edge, rawReceiver, ctx.nodeByID[edge.From])
	if root == nil {
		return 0, false
	}
	rootPointer := typeRefIsPointer(rawReceiver)
	type queueItem struct {
		typeID  string
		pointer bool
		depth   int
	}
	queue := []queueItem{{typeID: root.ID, pointer: rootPointer}}
	seen := map[string]bool{methodSetVisitKey(root.ID, rootPointer): true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, relation := range ctx.methodSetParents[current.typeID] {
			pointer := current.pointer || relation.pointer
			depth := current.depth + 1
			if relation.targetID == owner.ID && methodReceiverAllowed(candidate, pointer) {
				return depth, true
			}
			key := methodSetVisitKey(relation.targetID, pointer)
			if seen[key] {
				continue
			}
			seen[key] = true
			queue = append(queue, queueItem{typeID: relation.targetID, pointer: pointer, depth: depth})
		}
	}
	return 0, false
}

func methodReceiverAllowed(method *basetypes.Node, pointer bool) bool {
	if method == nil || method.Meta == nil {
		return true
	}
	receiverPointer, _ := method.Meta[basetypes.MetaRecvIsPtr].(bool)
	return !receiverPointer || pointer
}

func typeRefIsPointer(typeName string) bool {
	return strings.HasPrefix(strings.TrimSpace(typeName), "*")
}

func methodSetVisitKey(typeID string, pointer bool) string {
	if pointer {
		return typeID + "\x00pointer"
	}
	return typeID + "\x00value"
}
