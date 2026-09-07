package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestResolveBuiltinSymbolRequiresIntrinsicBuiltinEvidence(t *testing.T) {
	tests := []struct {
		name       string
		language   string
		symbol     string
		nodeKind   basetypes.NodeKind
		wantResult bool
	}{
		{name: "go standard library name", language: basetypes.LanguageGo, symbol: "Get", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "python standard library name", language: basetypes.LanguagePython, symbol: "system", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "typescript standard library name", language: basetypes.LanguageTypeScript, symbol: "exec", nodeKind: basetypes.KindFunction, wantResult: false},
		{name: "go intrinsic builtin", language: basetypes.LanguageGo, symbol: "len", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "python intrinsic builtin", language: basetypes.LanguagePython, symbol: "len", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "typescript intrinsic builtin", language: basetypes.LanguageTypeScript, symbol: "eval", nodeKind: basetypes.KindFunction, wantResult: true},
		{name: "member call is not a global builtin", language: basetypes.LanguagePython, symbol: "len", nodeKind: basetypes.KindMethod, wantResult: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore()
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "caller", FilePath: "src/main", Language: tt.language}
			edge := &basetypes.Edge{
				From: caller.ID,
				To:   basetypes.ToNode{NodeKind: tt.nodeKind, Name: tt.symbol, Method: tt.symbol, Language: tt.language, IsResolved: false}.ToNodeID(),
				Kind: basetypes.EdgeCalls,
			}
			if err := store.AddNodeContext(context.Background(), caller); err != nil {
				t.Fatal(err)
			}
			resolver := New(store)
			resolverContext := mustBuildResolverContext(t, context.Background(), store)
			target := basetypes.ToNodeFromID(edge.To)
			resolved, err := resolver.resolveBuiltinSymbol(resolverContext, edge, target, tt.symbol)
			if err != nil {
				t.Fatal(err)
			}
			if resolved != tt.wantResult {
				t.Fatalf("resolveBuiltinSymbol() = %t, want %t", resolved, tt.wantResult)
			}
		})
	}
}
