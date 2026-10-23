package calltarget

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// cppReceiverType projects selector fields only after selecting the exact lexical root.
func cppReceiverType(ctx *ResolverContext, edge *basetypes.Edge, selected basetypes.LexicalLookup) string {
	if selected.State != basetypes.LexicalBound || selected.Binding.TypeName == "" || cppDependentReceiver(ctx, edge, selected.Binding) {
		return ""
	}
	current := selected.Binding.TypeName
	path, _ := edge.Meta[basetypes.MetaReceiverPath].(string)
	if path == "" {
		return current
	}
	parts := strings.Split(strings.ReplaceAll(path, "->", "."), ".")
	if strings.TrimSpace(parts[0]) != selected.Binding.Name {
		return ""
	}
	for _, member := range parts[1:] {
		field := cppReceiverField(ctx, edge, current, strings.TrimSpace(member))
		if field == nil {
			return ""
		}
		current, _ = field.Meta[basetypes.MetaFieldType].(string)
		if current == "" {
			return ""
		}
	}
	return current
}

// cppReceiverField requires one exact visible field declaration for each selector step.
func cppReceiverField(ctx *ResolverContext, edge *basetypes.Edge, owner, name string) *basetypes.Node {
	var found *basetypes.Node
	for _, node := range ctx.nodesByName[name] {
		if node.Kind != basetypes.KindField || node.TypeName != owner || !cppSourceDeclarationProven(ctx, edge, node) {
			continue
		}
		if found != nil && found.ID != node.ID {
			return nil
		}
		found = node
	}
	return found
}
