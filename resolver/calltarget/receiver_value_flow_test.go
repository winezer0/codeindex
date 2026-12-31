package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveMethodCall_ReceiverValueFlowResolvesOwner verifies production call resolution consumes structural receiver flow.
func TestResolveMethodCall_ReceiverValueFlowResolvesOwner(t *testing.T) {
	store := newTestStore()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "main.py", PkgName: "demo", Language: basetypes.LanguagePython}
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindLocal, Name: "created", FilePath: "main.py", PkgName: "demo", StartLine: 2, Language: basetypes.LanguagePython}
	receiver := &basetypes.Node{ID: "receiver", Kind: basetypes.KindLocal, Name: "service", FilePath: "main.py", PkgName: "demo", StartLine: 3, Language: basetypes.LanguagePython}
	owner := &basetypes.Node{ID: "service-type", Kind: basetypes.KindType, Name: "Service", FilePath: "service.py", PkgName: "demo", Language: basetypes.LanguagePython}
	method := &basetypes.Node{ID: "service-run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Service", FilePath: "service.py", PkgName: "demo", Language: basetypes.LanguagePython}
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "run", Method: "run", Language: basetypes.LanguagePython}.InitToNodeID()
	call := makeEdge(caller.ID, target, basetypes.EdgeCalls)
	call.SourceFile, call.Line = "main.py", 4
	call.Meta = map[string]any{basetypes.MetaReceiver: receiver.Name}
	typedAs := &basetypes.Edge{From: source.ID, To: owner.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceConstructorDataflow,
	}}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller, source, receiver, owner, method}, []*basetypes.Edge{
		{From: receiver.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "main.py", Line: 3},
		{From: method.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "service.py", Line: 1},
		{From: source.ID, To: receiver.ID, Kind: basetypes.EdgeValueFlow, SourceFile: "main.py", Line: 3},
		typedAs, call,
	}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count != 1 {
		t.Fatalf("resolved count = %d, want 1", count)
	}
	if findEdge(store, caller.ID, method.ID, basetypes.EdgeCalls) == nil {
		t.Fatal("receiver value flow did not resolve the owner method")
	}
}
