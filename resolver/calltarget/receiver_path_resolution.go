package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/callresolution"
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
		current = r.receiverPathFieldTypeForEdge(ctx, edge, current, member)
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
	return r.receiverPathFieldTypeForEdge(ctx, nil, current, member)
}

func (r *Resolver) receiverPathFieldTypeForEdge(ctx *ResolverContext, edge *basetypes.Edge, current, member string) string {
	current = strings.TrimLeft(strings.TrimSpace(current), "*")
	packagePath, typeName := splitReceiverType(current)
	if candidate := receiverPathFieldCandidate(ctx, packagePath, typeName, member); candidate != nil {
		raw, _ := candidate.Meta[basetypes.MetaFieldType].(string)
		if edge != nil {
			raw = qualifyReceiverFieldImport(ctx, candidate, raw)
		}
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

// receiverPathFieldCandidate requires one exact owner type before a field can extend receiver identity.
func receiverPathFieldCandidate(ctx *ResolverContext, packagePath, typeName, member string) *basetypes.Node {
	if ctx == nil || packagePath == "" || typeName == "" || member == "" {
		return nil
	}
	var selected *basetypes.Node
	for _, candidate := range ctx.nodesByName[member] {
		if candidate == nil || candidate.Kind != basetypes.KindField || !sameReceiverType(candidate, packagePath, typeName) {
			continue
		}
		if selected != nil && selected.ID != candidate.ID {
			return nil
		}
		selected = candidate
	}
	return selected
}

// qualifyReceiverFieldImport maps a source package's import alias to the imported type's canonical path.
func qualifyReceiverFieldImport(ctx *ResolverContext, field *basetypes.Node, raw string) string {
	if ctx == nil || field == nil || !strings.Contains(raw, ".") {
		return raw
	}
	qualifier, typeName := splitReceiverType(strings.TrimLeft(strings.TrimSpace(raw), "*"))
	if qualifier == "" || typeName == "" {
		return raw
	}
	key := importBindingFileKey{scopeID: field.ScopeID, filePath: canonicalGraphPath(field.FilePath)}
	if imported, ok := ctx.importAliasesByFile[key][qualifier]; ok && imported.importPath != "" {
		return imported.importPath + "." + typeName
	}
	return raw
}

// goFieldCandidate resolves a Go field only from the exact value type carried by its receiver path.
func (r *Resolver) goFieldCandidate(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if r == nil || ctx == nil || edge == nil || edge.Meta == nil {
		return nil
	}
	parts := splitReceiverPath(edge.Meta[basetypes.MetaReceiverPath])
	if len(parts) == 0 {
		return nil
	}
	current := r.receiverPathRootType(ctx, edge, parts[0])
	if current == "" {
		return nil
	}
	for _, member := range parts[1:] {
		current = r.receiverPathFieldTypeForEdge(ctx, edge, current, member)
		if current == "" {
			return nil
		}
	}
	packagePath, typeName := splitReceiverType(current)
	return receiverPathFieldCandidate(ctx, packagePath, typeName, toNodeSymbolName(basetypes.ToNodeFromID(edge.To)))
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

// javaInheritedFieldEdge identifies an access whose superclass needs graph resolution.
func javaInheritedFieldEdge(edge *basetypes.Edge) bool {
	if edge == nil || (edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites) || edgeLanguage(edge) != basetypes.LanguageJava {
		return false
	}
	parent, _ := edge.Meta[basetypes.MetaScopeParent].(string)
	return parent != ""
}

const javaMaxInheritanceDepth = 16

// javaInheritedFieldCandidate resolves the nearest accessible superclass declaration.
func javaInheritedFieldCandidate(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edge == nil {
		return nil
	}
	parentName, _ := edge.Meta[basetypes.MetaScopeParent].(string)
	name := toNodeSymbolName(basetypes.ToNodeFromID(edge.To))
	return javaInheritedFieldCandidateFrom(ctx, edge.From, parentName, name)
}

// javaInheritedFieldSourceCandidate reads a structured unresolved field source.
func javaInheritedFieldSourceCandidate(ctx *ResolverContext, edge *basetypes.Edge) (*basetypes.Node, bool) {
	if edge == nil || edge.Kind != basetypes.EdgeArgOf || edgeLanguage(edge) != basetypes.LanguageJava {
		return nil, false
	}
	source := basetypes.ToNodeFromID(edge.From)
	if source.NodeKind != basetypes.KindField || source.TypeName == "" || source.Name == "" {
		return nil, false
	}
	owner, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	return javaInheritedFieldCandidateFrom(ctx, owner, source.TypeName, source.Name), true
}

// javaInheritedFieldCandidateFrom follows a bounded direct-parent chain.
func javaInheritedFieldCandidateFrom(ctx *ResolverContext, ownerID, parentName, name string) *basetypes.Node {
	if ctx == nil || ownerID == "" || name == "" {
		return nil
	}
	if parentName == "" {
		return nil
	}
	owner := ctx.nodeByID[ownerID]
	child := methodOwnerTypeNode(ctx, owner)
	if child == nil {
		return nil
	}
	seen := map[string]bool{child.ID: true}
	packagePathClear := true
	for depth := 0; depth < javaMaxInheritanceDepth; depth++ {
		parent := javaUniqueParentType(ctx, child, parentName)
		if parent == nil || seen[parent.ID] || !javaDeclaredParent(ctx, child, parent) {
			return nil
		}
		seen[parent.ID] = true
		packagePathClear = packagePathClear && callresolution.SameMethodSetNamespace(child, parent)
		if field, declared := javaDeclaredMemberField(ctx, parent, name); declared {
			if field == nil || !javaInheritedFieldVisible(field, packagePathClear) {
				return nil
			}
			return field
		}
		child = parent
		parentName, _ = parent.Meta[basetypes.MetaScopeParent].(string)
		if parentName == "" {
			return nil
		}
	}
	return nil
}

// javaInheritedFieldVisible applies visibility to a proven subclass chain.
func javaInheritedFieldVisible(field *basetypes.Node, samePackageChain bool) bool {
	visibility, _ := field.Meta[basetypes.MetaVisibility].(string)
	switch visibility {
	case basetypes.VisibilityPrivate:
		return false
	case basetypes.VisibilityPublic, basetypes.VisibilityProtected:
		return true
	default:
		return samePackageChain
	}
}

// javaDeclaredParent checks the child's direct extends evidence.
func javaDeclaredParent(ctx *ResolverContext, child, parent *basetypes.Node) bool {
	for _, edge := range ctx.outEdgesByNode[child.ID] {
		if edge == nil || edge.Kind != basetypes.EdgeExtends {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if toNodeSymbolName(target) != parent.Name {
			continue
		}
		if target.IsResolved {
			return edge.To == parent.ID
		}
		if target.PkgName == "" {
			return callresolution.SameMethodSetNamespace(child, parent)
		}
		return javaImportedParentMatches(target.PkgName, parent)
	}
	return false
}

// javaUniqueParentType selects one type using the direct extends identity.
func javaUniqueParentType(ctx *ResolverContext, child *basetypes.Node, name string) *basetypes.Node {
	shortName := name[strings.LastIndex(name, ".")+1:]
	var parent *basetypes.Node
	for _, candidate := range ctx.nodesByName[shortName] {
		if candidate == nil || candidate.Kind != basetypes.KindType || !javaSameGraphScope(child, candidate) ||
			!javaParentNameMatches(ctx, child, name, candidate) || !javaDeclaredParent(ctx, child, candidate) {
			continue
		}
		if parent != nil {
			return nil
		}
		parent = candidate
	}
	return parent
}

// javaParentNameMatches checks the declaration's qualified or imported identity.
func javaParentNameMatches(ctx *ResolverContext, child *basetypes.Node, name string, parent *basetypes.Node) bool {
	if strings.Contains(name, ".") {
		return javaImportedParentMatches(name, parent)
	}
	key := importBindingFileKey{scopeID: child.ScopeID, filePath: canonicalGraphPath(child.FilePath)}
	if imported, ok := ctx.importAliasesByFile[key][name]; ok {
		return javaImportedParentMatches(imported.importPath, parent)
	}
	return callresolution.SameMethodSetNamespace(child, parent)
}

// javaImportedParentMatches requires an exact imported class path.
func javaImportedParentMatches(importPath string, parent *basetypes.Node) bool {
	path := strings.ReplaceAll(importPath, "/", ".")
	return parent != nil && path == parent.PkgName+"."+parent.Name
}

// javaSameGraphScope prevents a matching import path from crossing graph identities.
func javaSameGraphScope(left, right *basetypes.Node) bool {
	return left != nil && right != nil && left.ScopeID == right.ScopeID &&
		left.WorkspaceID == right.WorkspaceID && left.RepoPrefix == right.RepoPrefix
}

// javaDeclaredMemberField finds one exact member and reports any declaration.
func javaDeclaredMemberField(ctx *ResolverContext, parent *basetypes.Node, name string) (*basetypes.Node, bool) {
	var field *basetypes.Node
	for _, candidate := range ctx.nodesByName[name] {
		if !javaFieldMemberOf(ctx, candidate, parent) {
			continue
		}
		if field != nil {
			return nil, true
		}
		field = candidate
	}
	return field, field != nil
}

// javaFieldMemberOf checks the exact declaration owner, including private members.
func javaFieldMemberOf(ctx *ResolverContext, field, parent *basetypes.Node) bool {
	if field == nil || parent == nil || (field.Kind != basetypes.KindField && field.Kind != basetypes.KindConstant) || !callresolution.SameMethodSetNamespace(parent, field) {
		return false
	}
	for _, edge := range ctx.outEdgesByNode[field.ID] {
		if edge != nil && edge.Kind == basetypes.EdgeMemberOf && edge.To == parent.ID {
			return true
		}
	}
	return false
}
