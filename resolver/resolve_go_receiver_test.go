package resolver

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveGoEmbeddedReceiverMethod resolves a method through Go struct embedding.
func TestResolveGoEmbeddedReceiverMethod(t *testing.T) {
	store := graph_memory.New()
	owner := &basetypes.Node{ID: "type_impl", Kind: basetypes.KindType, Name: "InterfaceImpl", Language: basetypes.LanguageGo}
	child := &basetypes.Node{ID: "type_child", Kind: basetypes.KindType, Name: "VulnChild", Language: basetypes.LanguageGo}
	parent := &basetypes.Node{ID: "type_parent", Kind: basetypes.KindType, Name: "VulnParent", Language: basetypes.LanguageGo}
	caller := &basetypes.Node{ID: "method_run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "InterfaceImpl", Language: basetypes.LanguageGo}
	target := &basetypes.Node{ID: "method_exec", Kind: basetypes.KindMethod, Name: "Exec", TypeName: "VulnParent", Language: basetypes.LanguageGo}
	call := makeEdge(caller.ID, basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Exec", Method: "Exec", Language: basetypes.LanguageGo,
	}.ToNodeID(), basetypes.EdgeCalls)
	call.Meta = map[string]any{basetypes.MetaReceiverType: "InterfaceImpl"}

	store.AddBatchContext(context.Background(), []*basetypes.Node{owner, child, parent, caller, target}, []*basetypes.Edge{
		{From: owner.ID, To: child.ID, Kind: basetypes.EdgeComposes, Meta: embeddedCompositionMeta()},
		{From: child.ID, To: parent.ID, Kind: basetypes.EdgeComposes, Meta: embeddedCompositionMeta()},
		call,
	})

	if count := mustResolveAll(t, New(store)); count < 1 {
		t.Fatalf("expected a resolved embedded receiver call, got %d changes", count)
	}
	resolved := findEdge(store, caller.ID, target.ID, basetypes.EdgeCalls)
	if resolved == nil {
		t.Fatal("embedded receiver call should resolve to the parent method")
	}
	if resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", resolved.Origin)
	}
}

func embeddedCompositionMeta() map[string]any {
	return map[string]any{
		basetypes.MetaCompositionKind: basetypes.CompositionKindEmbedded,
		basetypes.MetaPromotesMethods: true,
		basetypes.MetaEmbeddedPointer: false,
	}
}
