package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptEscapedImportPathRemainsUnconfirmed checks indexed call targets.
func TestTypeScriptEscapedImportPathRemainsUnconfirmed(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seenBad, seenGood := false, false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "EscapedImportPath.ts" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if edge.Line == 6 {
			if target.PkgName != "" || target.ImportType != "" {
				t.Fatalf("escaped import resolved to module: %#v", target)
			}
			seenBad = true
		}
		if edge.Line == 7 && target.PkgName == "./lib" && target.Name == "send" {
			seenGood = true
		}
	}
	if !seenBad || !seenGood {
		t.Fatalf("escaped=%v exact=%v", seenBad, seenGood)
	}
}

// TestTypeScriptSwitchLexicalBindingShadowsImport checks indexed case call targets.
func TestTypeScriptSwitchLexicalBindingShadowsImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "SwitchImportShadow.ts" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		target := basetypes.ToNodeFromID(edge.To)
		if target.Name != "send" || (edge.Line != 4 && edge.Line != 5 && edge.Line != 7) {
			continue
		}
		if edge.Line < 7 && target.PkgName != "" {
			t.Fatalf("switch lexical binding borrowed import: %#v", target)
		}
		if edge.Line == 7 && target.PkgName != "./api" {
			t.Fatalf("visible import lost after switch: %#v", target)
		}
		seen[edge.Line] = true
	}
	if !seen[4] || !seen[5] || !seen[7] {
		t.Fatalf("missing switch call sites: %v", seen)
	}
}

// TestTypeScriptConstructorReceiverTypePersists checks inferred local call targets.
func TestTypeScriptConstructorReceiverTypePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "ConstructorReceiver.ts" || edge.Kind != basetypes.EdgeCalls || edge.Line != 4 {
			continue
		}
		if target := basetypes.ToNodeFromID(edge.To); edge.Meta[basetypes.MetaReceiverType] != "ConstructorReceiverAlpha" || target.Name != "constructRun" {
			t.Fatalf("constructor receiver call changed after indexing: %#v", edge)
		}
		return
	}
	t.Fatal("missing indexed constructor receiver call")
}

// TestTypeScriptSwitchReceiverTypesPersist checks case and outer call evidence.
func TestTypeScriptSwitchReceiverTypesPersist(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[int]string{6: "SwitchBeta", 7: "", 9: "SwitchAlpha"}
	seen := map[int]bool{}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "SwitchReceiverType.ts" || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		expected, ok := want[edge.Line]
		target := basetypes.ToNodeFromID(edge.To)
		if !ok || (target.Method != "switchRun" && target.Name != "switchRun") {
			continue
		}
		actual, _ := edge.Meta[basetypes.MetaReceiverType].(string)
		if actual != expected {
			t.Fatalf("line %d receiver=%q, want %q", edge.Line, actual, expected)
		}
		seen[edge.Line] = true
	}
	if len(seen) != len(want) {
		t.Fatalf("missing case and outer calls: %v", seen)
	}
}

// TestTypeScriptSwitchFieldScopePersists checks field targets across switch cases.
func TestTypeScriptSwitchFieldScopePersists(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[int]string{6: "BetaField", 9: "AlphaField"}
	seen := map[int]bool{}
	unknown := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "SwitchFieldScope.ts" || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if edge.Line == 7 {
			if !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("default arm borrowed a field target: %#v", edge)
			}
			unknown = true
			continue
		}
		owner, ok := want[edge.Line]
		if !ok {
			continue
		}
		if target := basetypes.ToNodeFromID(edge.To); target.TypeName != owner || target.Name != "value" {
			t.Fatalf("line %d field target=%#v, want %s.value", edge.Line, target, owner)
		}
		seen[edge.Line] = true
	}
	if len(seen) != len(want) || !unknown {
		t.Fatalf("switch field reads=%v unknown=%t", seen, unknown)
	}
}

// TestTypeScriptSwitchDeclarationShadowsField checks class bindings across cases.
func TestTypeScriptSwitchDeclarationShadowsField(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seenOuter := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "SwitchDeclarationShadow.ts" || edge.Kind != basetypes.EdgeReads {
			continue
		}
		if target := basetypes.ToNodeFromID(edge.To); target.TypeName == "Outer" && target.Name == "value" {
			if edge.Line == 5 || edge.Line == 6 {
				t.Fatalf("switch declaration borrowed Outer.value: %#v", edge)
			}
			seenOuter = seenOuter || edge.Line == 8
		}
	}
	if !seenOuter {
		t.Fatal("missing post-switch Outer.value read")
	}
}

// TestTypeScriptShadowedConstructorStaysUnconfirmed checks indexed receiver evidence.
func TestTypeScriptShadowedConstructorStaysUnconfirmed(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || filepath.Base(edge.SourceFile) != "ShadowConstructor.ts" || edge.Kind != basetypes.EdgeCalls || edge.Line != 4 {
			continue
		}
		if edge.Meta[basetypes.MetaReceiverType] == "ShadowBox" || !basetypes.IsUnresolvedTarget(edge.To) {
			t.Fatalf("parameter constructor borrowed local class: %#v", edge)
		}
		return
	}
	t.Fatal("missing shadowed constructor call")
}

// TestTypeScriptNestWebSocketNeedsImport checks provider-backed route contracts.
func TestTypeScriptNestWebSocketNeedsImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	handlers := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "NestWebSocketImports.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS {
			continue
		}
		if node.Name != "/chat/joined" || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindWebSocket {
			t.Fatalf("local decorator claimed NestJS WebSocket route: %#v", node)
		}
		if names, ok := node.Meta[basetypes.MetaRouteHandlers].([]string); ok && len(names) == 1 {
			handlers[names[0]] = true
		}
	}
	if !handlers["handle"] || !handlers["handleSecond"] || len(handlers) != 2 {
		t.Fatalf("imported gateway handlers=%v", handlers)
	}
}
