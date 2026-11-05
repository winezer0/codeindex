package calltarget

import (
	"strings"

	"github.com/winezer0/codeindex/resolver/callresolution"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// inferFieldFactoryReceiverType promotes only an actual catalog field over a weak textual receiver hint.
func (r *Resolver) inferFieldFactoryReceiverType(ctx *ResolverContext, call *basetypes.Edge, method string) string {
	bindings, field := fieldFactoryBindings(ctx, call)
	if field == "" || len(bindings) == 0 {
		return ""
	}
	return inferBoundFactoryReceiverType(call, callresolution.FactoryReceiverRequest{FieldName: field,
		Bindings: factoryBindingFacts(r, ctx, bindings), MethodName: method,
		CallArity: receiverCallArgCount(call), Catalog: factoryCatalogAdapter{}})
}

// inferBoundFactoryReceiverType applies the single factory and field contract authority.
func inferBoundFactoryReceiverType(call *basetypes.Edge, request callresolution.FactoryReceiverRequest) string {
	result := callresolution.InferFactoryReceiver(request)
	if result.ReceiverType == "" {
		return ""
	}
	markResolvedImportPath(call, result.PackagePath)
	return result.ReceiverType
}

// fieldFactoryBindings uses one actual owned field read and its prior result binding.
func fieldFactoryBindings(ctx *ResolverContext, call *basetypes.Edge) (map[*basetypes.Edge]struct{}, string) {
	if ctx == nil || call == nil {
		return nil, ""
	}
	values := basetypes.CallReceiverValues(call.Meta)
	if len(values) != 1 {
		return nil, ""
	}
	read := factoryReceiverRead(ctx, call, values[0])
	if read == nil || read.Meta[basetypes.MetaCallerCallable] != call.From || read.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead || len(basetypes.ValuePossibleObjects(read.Meta)) > 1 {
		return nil, ""
	}
	field, _ := read.Meta[basetypes.MetaFieldPath].(string)
	object, _ := read.Meta[basetypes.MetaMemoryLocation].(string)
	if field == "" || field == basetypes.ContentStorageField || strings.ContainsAny(field, ".[]") || object == "" {
		return nil, ""
	}
	parent := ctx.nodeByID[object]
	if parent == nil || parent.Meta[basetypes.MetaCallerCallable] != call.From || parent.ScopeID != read.ScopeID {
		return nil, ""
	}
	return factoryObjectBindings(ctx, call, object), field
}

// factoryReceiverRead accepts a field read through bounded uniquely assigned owned local aliases.
func factoryReceiverRead(ctx *ResolverContext, call *basetypes.Edge, value string) *basetypes.Node {
	seen := map[string]bool{}
	for range basetypes.MaxContentOriginDepth {
		if seen[value] {
			return nil
		}
		seen[value] = true
		node := ctx.nodeByID[value]
		if node == nil || node.Meta[basetypes.MetaValueAccess] == basetypes.ValueAccessRead {
			return node
		}
		if !receiverLocalInCall(node, call) {
			return nil
		}
		value = factoryReceiverCopy(ctx, call, value)
		if value == "" {
			return nil
		}
	}
	return nil
}

// factoryReceiverCopy follows one actual plain local assignment without ambiguous or uncertain inputs.
func factoryReceiverCopy(ctx *ResolverContext, call *basetypes.Edge, value string) string {
	var source string
	for _, edge := range ctx.inEdgesByNode[value] {
		if edge.Kind == basetypes.EdgeReturnsTo {
			return ""
		}
		if edge.Kind != basetypes.EdgeValueFlow {
			continue
		}
		if source != "" || edge.SourceFile != call.SourceFile || edge.Line <= 0 || edge.Line >= call.Line ||
			edge.Meta[basetypes.MetaValueAssumption] != nil || edge.Meta[basetypes.MetaCandidate] == true || edge.Meta[basetypes.MetaFieldPath] != nil {
			return ""
		}
		node := ctx.nodeByID[edge.From]
		if node == nil || !factoryCopyOwned(edge, node, call.From) {
			return ""
		}
		source = edge.From
	}
	return source
}

// factoryCopyOwned uses actual assignment ownership when a declaration has no callable metadata.
func factoryCopyOwned(edge *basetypes.Edge, node *basetypes.Node, owner string) bool {
	declared, _ := node.Meta[basetypes.MetaCallerCallable].(string)
	assigned, _ := edge.Meta[basetypes.MetaCallerCallable].(string)
	return owner != "" && (declared == owner || assigned == owner) &&
		(declared == "" || declared == owner) && (assigned == "" || assigned == owner)
}

// factoryObjectBindings follows explicit reference bindings, not name or allocation spelling.
func factoryObjectBindings(ctx *ResolverContext, call *basetypes.Edge, object string) map[*basetypes.Edge]struct{} {
	bindings := make(map[*basetypes.Edge]struct{})
	for _, binding := range ctx.inEdgesByNode[object] {
		if isPriorReturnsTo(binding, call) {
			bindings[binding] = struct{}{}
		}
	}
	for _, reference := range ctx.referencesByObject[object] {
		if reference.Meta[basetypes.MetaCallerCallable] != call.From || reference.StartLine <= 0 || reference.StartLine > call.Line || len(basetypes.ValuePossibleObjects(reference.Meta)) > 1 {
			continue
		}
		if binding := factoryReferenceResult(ctx, reference, call); binding != nil {
			bindings[binding] = struct{}{}
		}
	}
	return bindings
}

// factoryReferenceResult admits one result inside this exact binding expression, including await wrappers.
func factoryReferenceResult(ctx *ResolverContext, reference *basetypes.Node, call *basetypes.Edge) *basetypes.Edge {
	target, _ := reference.Meta[basetypes.MetaValueBindingTarget].(string)
	if target == "" || reference.StartCol <= 0 || reference.EndCol <= 0 || reference.EndLine != reference.StartLine {
		return nil
	}
	var found *basetypes.Edge
	for _, binding := range ctx.inEdgesByNode[target] {
		if !isPriorReturnsTo(binding, call) || binding.SourceFile != reference.FilePath || binding.Line != reference.StartLine || binding.SourceCol < reference.StartCol || binding.SourceCol >= reference.EndCol || binding.Meta[basetypes.MetaCallerCallable] != call.From {
			continue
		}
		if found != nil {
			return nil
		}
		found = binding
	}
	return found
}

// LookupField adapts only an exact declared field type, retaining its package identity.
func (factoryCatalogAdapter) LookupField(language, packagePath, receiverType, field string) (callresolution.FactoryReceiverResult, bool) {
	qualified, found := stdlib.LookupFieldType(language, packagePath, receiverType, field)
	if !found {
		qualified, found = externalapi.LookupFieldType(language, packagePath, receiverType, field)
	}
	if !found {
		return callresolution.FactoryReceiverResult{}, false
	}
	pkg := qualifiedReceiverPackage(qualified)
	if pkg == "" {
		pkg = packagePath
	}
	return callresolution.FactoryReceiverResult{ReceiverType: simpleTypeName(qualified), PackagePath: pkg}, true
}
