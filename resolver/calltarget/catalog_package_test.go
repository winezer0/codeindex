package calltarget

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestJVMReceiverImportIdentity preserves exact packages while accepting authoritative class imports.
func TestJVMReceiverImportIdentity(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, path string
		want       bool
	}{
		{"package", "java.util.concurrent", true},
		{"class", "java.util.concurrent.CompletableFuture", true},
		{"slash class", "java/util/concurrent/CompletableFuture", true},
		{"wrong package", "example.util.concurrent.CompletableFuture", false},
		{"wrong class", "java/util/concurrent/OtherFuture", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			edge := &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "join", Language: basetypes.LanguageJava}.InitToNodeID(), Meta: map[string]any{basetypes.MetaImportPath: test.path}}
			got, ok := builtinMethod("CompletableFuture", "join", edge)
			if ok != test.want || ok && got.pkgName != "java.util.concurrent" {
				t.Fatalf("builtinMethod() = %#v, %v; want exact package match %v", got, ok, test.want)
			}
		})
	}
}
