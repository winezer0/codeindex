package calltarget

import "github.com/winezer0/parser/basetypes"

// cppFieldCandidate requires the selected receiver and a visible exact C++ member declaration.
func cppFieldCandidate(ctx *ResolverContext, edge *basetypes.Edge) *basetypes.Node {
	if ctx == nil || edgeLanguage(edge) != basetypes.LanguageCpp || edge.Kind != basetypes.EdgeReads && edge.Kind != basetypes.EdgeWrites {
		return nil
	}
	target := basetypes.ToNodeFromID(edge.To)
	name, _ := edge.Meta[basetypes.MetaLexicalName].(string)
	if target.NodeKind != basetypes.KindField || target.TypeName == "" || name == "" {
		return nil
	}
	receiver := lexicalLookup(ctx, edge, name)
	receiverType := cppReceiverType(ctx, edge, receiver)
	if receiverType == "" || receiverType != target.TypeName {
		return nil
	}
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[target.Name] {
		if node.Kind != basetypes.KindField || node.TypeName != receiverType || !cppSourceDeclarationProven(ctx, edge, node) {
			continue
		}
		if found != nil && found.ID != node.ID {
			return nil
		}
		found = node
	}
	return found
}
