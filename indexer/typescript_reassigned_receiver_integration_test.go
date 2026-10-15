package indexer_test

import (
	"strconv"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptMutableAliasWriteKeepsReceiverUnresolved checks an executed let alias.
func TestTypeScriptMutableAliasWriteKeepsReceiverUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 8 || !strings.HasSuffix(edge.SourceFile, "MutableAlias.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("mutable alias write resolved stale receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing mutable alias receiver call")
}

// TestTypeScriptNestedAliasWriteKeepsReceiverUnresolved checks an inner-block alias.
func TestTypeScriptNestedAliasWriteKeepsReceiverUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 7 || !strings.HasSuffix(edge.SourceFile, "NestedAlias.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("nested alias write resolved stale receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing nested alias receiver call")
}

// TestTypeScriptDeepAliasWriteKeepsReceiverUnresolved checks a two-block alias chain.
func TestTypeScriptDeepAliasWriteKeepsReceiverUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 7 || !strings.HasSuffix(edge.SourceFile, "DeepAlias.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("deep alias write resolved stale receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing deep alias receiver call")
}

// TestTypeScriptDynamicThisDoesNotUseClassFieldType checks indexed call evidence.
func TestTypeScriptDynamicThisDoesNotUseClassFieldType(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[int]string{5: "", 6: "DynamicService"}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "DynamicThis.ts") || edge.Meta[basetypes.MetaReceiver] != "this.service" {
			continue
		}
		expected, ok := want[edge.Line]
		if !ok {
			continue
		}
		if expected == "" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("dynamic this borrowed class field type: %#v", edge)
			}
		} else if edge.Meta[basetypes.MetaReceiverType] != expected {
			t.Fatalf("arrow lost lexical this: %#v", edge)
		}
		delete(want, edge.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing dynamic-this calls: %v", want)
	}
}

// TestTypeScriptStaticAndInstanceThisKeepSeparateTypes checks Phase 1–3 receiver evidence.
func TestTypeScriptStaticAndInstanceThisKeepSeparateTypes(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	want := map[string]string{
		"6:this.shared": "StaticType", "6:this.instance": "",
		"7:this.instance": "InstanceType", "7:this.shared": "",
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "StaticThis.ts") {
			continue
		}
		receiver, _ := edge.Meta[basetypes.MetaReceiver].(string)
		key := strconv.Itoa(edge.Line) + ":" + receiver
		expected, ok := want[key]
		if !ok {
			continue
		}
		if expected == "" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("%s borrowed opposite-side field: %#v", key, edge)
			}
		} else if edge.Meta[basetypes.MetaReceiverType] != expected {
			t.Fatalf("%s lost field type: %#v", key, edge)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatalf("missing static/instance calls: %v", want)
	}
}

// TestTypeScriptReassignedReceiverStaysUnresolved checks conditional type evidence.
func TestTypeScriptReassignedReceiverStaysUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 17 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if !basetypes.IsUnresolvedTarget(edge.To) || edge.Meta[basetypes.MetaReceiverType] != nil {
				t.Fatalf("conditional receiver resolved: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing conditional receiver call")
}

// TestTypeScriptShadowedAssignmentPreservesOuterReceiver checks indexed binding identity.
func TestTypeScriptShadowedAssignmentPreservesOuterReceiver(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 23 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != "Alpha" || edge.Meta[basetypes.MetaReceiverMayVary] == true || basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("shadowed assignment demoted outer receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing outer receiver call")
}

// TestTypeScriptImmediateClosureWriteKeepsCallUnresolved checks an executed nested write.
func TestTypeScriptImmediateClosureWriteKeepsCallUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 29 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("immediate nested write resolved one receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing call after immediate nested write")
}

// TestTypeScriptNamedClosureWriteKeepsCallUnresolved checks a directly invoked const closure.
func TestTypeScriptNamedClosureWriteKeepsCallUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 36 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("called const closure resolved one receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing call after named closure write")
}

// TestTypeScriptConditionalClosureWriteKeepsCallUnresolved checks a possible nested invocation.
func TestTypeScriptConditionalClosureWriteKeepsCallUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 43 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("conditional closure write resolved one receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing call after conditional closure write")
}

// TestTypeScriptAliasedClosureWriteKeepsCallUnresolved checks indexed immutable aliases.
func TestTypeScriptAliasedClosureWriteKeepsCallUnresolved(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || edge.Line != 51 || !strings.HasSuffix(edge.SourceFile, "ScopedCalls.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaReceiver] == "item" {
			if edge.Meta[basetypes.MetaReceiverType] != nil || edge.Meta[basetypes.MetaReceiverMayVary] != true || !basetypes.IsUnresolvedTarget(edge.To) {
				t.Fatalf("aliased closure resolved one receiver: %#v", edge)
			}
			return
		}
	}
	t.Fatal("missing call after aliased closure write")
}
