package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// inferReceiverPathType resolves a bounded selector chain from existing graph facts.
func (r *Resolver) inferReceiverPathType(ctx *ResolverContext, edge *basetypes.Edge) string {
	if r == nil || ctx == nil || edge == nil || edge.Meta == nil {
		return ""
	}
	parts := splitReceiverPath(edge.Meta[basetypes.MetaReceiverPath])
	if len(parts) < 2 {
		return ""
	}
	current := r.receiverPathRootType(ctx, edge, parts[0])
	if current == "" {
		return ""
	}
	for _, member := range parts[1:] {
		current = r.receiverPathFieldType(ctx, current, member)
		if current == "" {
			return ""
		}
	}
	edge.Meta[basetypes.MetaReceiverType] = current
	edge.Meta[basetypes.MetaReceiverEvidence] = basetypes.ReceiverEvidenceTyped
	return current
}

func splitReceiverPath(value any) []string {
	raw, _ := value.(string)
	parts := strings.Split(strings.TrimSpace(raw), ".")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" && !strings.ContainsAny(part, "()[]") {
			result = append(result, part)
		}
	}
	return result
}

func (r *Resolver) receiverPathRootType(ctx *ResolverContext, edge *basetypes.Edge, root string) string {
	if root == "" {
		return ""
	}
	if edge.Meta != nil {
		if importPath, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && importPath != "" {
			return importPath
		}
	}
	if imported, ok := receiverPathImport(ctx, edge, root); ok {
		return imported.importPath
	}
	local := r.receiverLocalNode(ctx, edge, root)
	return r.receiverNodeType(ctx, local, map[string]bool{})
}

func receiverPathImport(ctx *ResolverContext, edge *basetypes.Edge, root string) (importedSymbol, bool) {
	if imported, ok := ctx.importedSymbolForEdge(edge, root); ok {
		return imported, true
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if imported, ok := ctx.importAliasesByFile[key][root]; ok {
		return imported, true
	}
	for _, binding := range ctx.bindingsByFile[key] {
		if binding.LocalName == root {
			return importedSymbolFromBinding(binding), true
		}
	}
	return importedSymbol{}, false
}

func (r *Resolver) receiverNodeType(ctx *ResolverContext, node *basetypes.Node, seen map[string]bool) string {
	if node == nil || seen[node.ID] {
		return ""
	}
	seen[node.ID] = true
	if typed := r.receiverTypedType(ctx, node.ID); typed != "" {
		return typed
	}
	for _, incoming := range ctx.inEdgesByNode[node.ID] {
		if incoming == nil || incoming.Kind != basetypes.EdgeValueFlow {
			continue
		}
		if source := ctx.nodeByID[incoming.From]; source != nil {
			if typed := r.receiverNodeType(ctx, source, seen); typed != "" {
				return typed
			}
		}
	}
	for _, incoming := range ctx.inEdgesByNode[node.ID] {
		if incoming == nil || incoming.Kind != basetypes.EdgeReturnsTo {
			continue
		}
		if source := ctx.nodeByID[incoming.From]; source != nil {
			if typed := receiverCallableReturnType(source, incoming); typed != "" {
				return typed
			}
		}
	}
	return ""
}

func (r *Resolver) receiverTypedType(ctx *ResolverContext, nodeID string) string {
	for _, outgoing := range ctx.outEdgesByNode[nodeID] {
		if outgoing == nil || (outgoing.Kind != basetypes.EdgeTypedAs && outgoing.Kind != basetypes.EdgeTypeCandidate && outgoing.Kind != basetypes.EdgeInstantiates) {
			continue
		}
		target := ctx.nodeByID[outgoing.To]
		if target == nil {
			targetRef := basetypes.ToNodeFromID(outgoing.To)
			return qualifiedReceiverType(targetRef.PkgName, targetRef.TypeName, targetRef.Name)
		}
		return qualifiedReceiverType(target.PkgName, target.TypeName, target.Name)
	}
	return ""
}

func receiverCallableReturnType(node *basetypes.Node, binding *basetypes.Edge) string {
	if node == nil || node.Meta == nil {
		return ""
	}
	if binding != nil && edgeReturnPosition(binding) != 0 {
		return ""
	}
	raw, _ := node.Meta[basetypes.MetaReturnType].(string)
	return qualifiedReceiverType(node.PkgName, raw, raw)
}

// edgeReturnPosition returns the positional return slot recorded on a binding edge.
func edgeReturnPosition(edge *basetypes.Edge) int {
	if edge == nil || edge.Meta == nil {
		return 0
	}
	switch value := edge.Meta[basetypes.MetaReturnPosition].(type) {
	case int:
		return value
	case int64:
		return int(value)
	case float64:
		return int(value)
	default:
		return 0
	}
}

func qualifiedReceiverType(pkg, typeName, fallback string) string {
	typeName = strings.TrimLeft(strings.TrimSpace(typeName), "*")
	if typeName == "" {
		typeName = strings.TrimLeft(strings.TrimSpace(fallback), "*")
	}
	if typeName == "" {
		return ""
	}
	if pkg == "" || strings.Contains(typeName, ".") {
		return typeName
	}
	return pkg + "." + typeName
}

func (r *Resolver) receiverPathFieldType(ctx *ResolverContext, current, member string) string {
	current = strings.TrimLeft(strings.TrimSpace(current), "*")
	packagePath, typeName := splitReceiverType(current)
	for _, candidate := range ctx.nodesByName[member] {
		if candidate == nil || candidate.Kind != basetypes.KindField || !sameReceiverType(candidate, packagePath, typeName) {
			continue
		}
		raw, _ := candidate.Meta[basetypes.MetaFieldType].(string)
		return qualifiedReceiverFieldType(raw, packagePath)
	}
	for _, candidate := range ctx.nodesByName[member] {
		if candidate == nil || candidate.Kind != basetypes.KindVariable || !sameReceiverPackage(candidate.PkgName, packagePath, typeName) {
			continue
		}
		return r.receiverNodeType(ctx, candidate, map[string]bool{})
	}
	return ""
}

func sameReceiverPackage(candidatePackage, packagePath, packageName string) bool {
	if candidatePackage == packagePath || candidatePackage == packageName {
		return true
	}
	return strings.HasSuffix(packagePath, "/"+candidatePackage)
}

func splitReceiverType(raw string) (string, string) {
	dot := strings.LastIndexByte(raw, '.')
	slash := strings.LastIndexByte(raw, '/')
	if dot <= slash {
		if slash >= 0 {
			return raw, ""
		}
		return "", raw
	}
	return raw[:dot], raw[dot+1:]
}

func sameReceiverType(node *basetypes.Node, packagePath, typeName string) bool {
	owner, _ := node.Meta[basetypes.MetaReceiver].(string)
	if owner == "" {
		owner = node.TypeName
	}
	return strings.TrimLeft(owner, "*") == strings.TrimLeft(typeName, "*") &&
		(packagePath == "" || node.PkgName == packagePath || strings.HasSuffix(node.PkgName, "."+packagePath))
}

func qualifiedReceiverFieldType(raw, ownerPackage string) string {
	raw = strings.TrimSpace(strings.TrimPrefix(raw, "*"))
	if raw == "" || strings.HasPrefix(raw, "[]") || strings.HasPrefix(raw, "map[") {
		return ""
	}
	if strings.Contains(raw, ".") || ownerPackage == "" {
		return raw
	}
	return ownerPackage + "." + raw
}
