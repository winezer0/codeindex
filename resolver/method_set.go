package resolver

import (
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type methodSetIdentity struct {
	scopeID string
	pkg     string
	name    string
}

func methodSetIdentityKey(identity methodSetIdentity) string {
	return identity.scopeID + "\x00" + identity.pkg + "\x00" + identity.name
}

func methodSetIdentityFromNode(node *basetypes.Node) methodSetIdentity {
	if node == nil {
		return methodSetIdentity{}
	}
	pkg := node.PkgName
	if pkg == "" {
		pkg = node.RepoPrefix
	}
	return methodSetIdentity{scopeID: node.ScopeID, pkg: pkg, name: typeNameFromNode(node)}
}

func methodSetIdentityCompatible(left, right methodSetIdentity) bool {
	if left.name == "" || right.name == "" || left.name != right.name {
		return false
	}
	if left.scopeID != "" && right.scopeID != "" && left.scopeID != right.scopeID {
		return false
	}
	if left.pkg != "" && right.pkg != "" && left.pkg != right.pkg {
		return false
	}
	return true
}

// buildMethodSetIndex records composition edges that explicitly promote methods.
// Composition is deliberately kept separate from typeParents: embedding is a
// method-set lookup rule, not nominal inheritance.
func (ctx *ResolverContext) buildMethodSetIndex(g graph_store.ContextReader) error {
	edges, err := graph_store.ReadAllEdgesStrict(ctx.context, g)
	if err != nil {
		return err
	}
	for _, edge := range edges {
		if !promotesMethods(edge) {
			continue
		}
		childNode := ctx.nodeByID[edge.From]
		child := methodSetIdentityFromNode(childNode)
		parentName := typeNameFromEdgeTarget(ctx, edge.To)
		if child.name == "" || parentName == "" || child.name == parentName {
			continue
		}
		parentIdentities := methodSetParentIdentities(ctx, child, parentName)
		for _, parent := range parentIdentities {
			key := methodSetIdentityKey(child)
			ctx.methodSetParents[key] = appendUniqueString(ctx.methodSetParents[key], methodSetIdentityKey(parent))
		}
	}
	for child := range ctx.methodSetParents {
		sort.Strings(ctx.methodSetParents[child])
	}
	return nil
}

func methodSetParentIdentities(ctx *ResolverContext, child methodSetIdentity, parentName string) []methodSetIdentity {
	var result []methodSetIdentity
	for _, node := range ctx.nodesByName[parentName] {
		if node == nil || (node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface) {
			continue
		}
		parent := methodSetIdentityFromNode(node)
		if methodSetIdentityCompatible(child, parent) {
			result = append(result, parent)
		}
	}
	if len(result) == 0 {
		result = append(result, methodSetIdentity{scopeID: child.scopeID, pkg: child.pkg, name: simpleTypeName(parentName)})
	}
	sort.SliceStable(result, func(i, j int) bool {
		return methodSetIdentityKey(result[i]) < methodSetIdentityKey(result[j])
	})
	return result
}

func promotesMethods(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeComposes || edge.Meta == nil {
		return false
	}
	kind, _ := edge.Meta[basetypes.MetaCompositionKind].(string)
	promotes, _ := edge.Meta[basetypes.MetaPromotesMethods].(bool)
	return kind == basetypes.CompositionKindEmbedded && promotes
}

func appendUniqueString(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// promotedMethodDepth returns the shortest embedding path from receiverType
// to candidateType. A direct method therefore wins over a promoted method,
// while nested embedding remains resolvable without changing type relations.
func (ctx *ResolverContext) promotedMethodDepth(edge *basetypes.Edge, receiverType string, candidate *basetypes.Node) (int, bool) {
	if candidate == nil {
		return 0, false
	}
	candidateIdentity := methodSetIdentityFromNode(candidate)
	receiverIdentities := methodSetReceiverIdentities(ctx, edge, receiverType)
	if len(receiverIdentities) == 0 || candidateIdentity.name == "" {
		return 0, false
	}
	type item struct {
		name  string
		depth int
	}
	queue := make([]item, 0, len(receiverIdentities))
	seen := make(map[string]bool, len(receiverIdentities))
	for _, identity := range receiverIdentities {
		key := methodSetIdentityKey(identity)
		queue = append(queue, item{name: key})
		seen[key] = true
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, parent := range ctx.methodSetParents[current.name] {
			if methodSetIdentityKey(candidateIdentity) == parent {
				return current.depth + 1, true
			}
			if seen[parent] {
				continue
			}
			seen[parent] = true
			queue = append(queue, item{name: parent, depth: current.depth + 1})
		}
	}
	return 0, false
}

func methodSetReceiverIdentities(ctx *ResolverContext, edge *basetypes.Edge, receiverType string) []methodSetIdentity {
	receiverName := simpleTypeName(receiverType)
	if receiverName == "" {
		return nil
	}
	var result []methodSetIdentity
	caller := (*basetypes.Node)(nil)
	if ctx != nil && edge != nil {
		caller = ctx.nodeByID[edge.From]
	}
	if caller != nil {
		callerIdentity := methodSetIdentityFromNode(caller)
		callerIdentity.name = receiverName
		result = append(result, callerIdentity)
	}
	for _, node := range ctx.nodesByName[receiverName] {
		if node == nil || (node.Kind != basetypes.KindType && node.Kind != basetypes.KindInterface) {
			continue
		}
		identity := methodSetIdentityFromNode(node)
		if caller != nil && !methodSetIdentityCompatible(methodSetIdentityFromNode(caller), identity) {
			continue
		}
		if !containsMethodSetIdentity(result, identity) {
			result = append(result, identity)
		}
	}
	if !containsMethodSetIdentity(result, methodSetIdentity{name: receiverName}) {
		result = append(result, methodSetIdentity{name: receiverName})
	}
	return result
}

func containsMethodSetIdentity(values []methodSetIdentity, target methodSetIdentity) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
