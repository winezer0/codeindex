package indexer_test

import (
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptNestProviderOverridesKeepConfirmedToken checks object write order after indexing.
func TestTypeScriptNestProviderOverridesKeepConfirmedToken(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeProvides || !strings.HasSuffix(edge.SourceFile, "NestProviderOverrides.ts") {
			continue
		}
		if edge.Meta[basetypes.MetaBinding] == nil {
			continue
		}
		count++
		if edge.Meta[basetypes.MetaProvidesFor] != "RIGHT" || edge.Meta[basetypes.MetaBinding] != "useClass" {
			t.Fatalf("unconfirmed provider persisted: %#v", edge)
		}
	}
	if count != 1 {
		t.Fatalf("confirmed providers = %d, want 1", count)
	}
}

// TestTypeScriptNestInjectAliasPersistsConsumer checks the imported decorator alias.
func TestTypeScriptNestInjectAliasPersistsConsumer(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeConsumes || !strings.HasSuffix(edge.SourceFile, "NestAlias.ts") || edge.Meta[basetypes.MetaDIToken] == nil {
			continue
		}
		if edge.Meta[basetypes.MetaDIToken] != "SERVICE" || edge.Line != 4 {
			t.Fatalf("unexpected NestJS consumer: %#v", edge)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("NestJS alias consumers = %d, want 1", count)
	}
	dispatch := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls && strings.HasSuffix(edge.SourceFile, "NestAlias.ts") && edge.Meta[basetypes.MetaDispatchDecorator] == "UseGuards" {
			if edge.Meta[basetypes.MetaReceiverType] != "AuthGuard" || edge.Line != 9 {
				t.Fatalf("unexpected aliased dispatch: %#v", edge)
			}
			dispatch++
		}
	}
	if dispatch != 1 {
		t.Fatalf("NestJS alias dispatches = %d, want 1", dispatch)
	}
}

// TestTypeScriptNestInjectRequiresVisibleImport persists only real NestJS consumers.
func TestTypeScriptNestInjectRequiresVisibleImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	seenGood := false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeConsumes || !strings.HasSuffix(edge.SourceFile, "NestDecoratorShadow.ts") {
			continue
		}
		token, _ := edge.Meta[basetypes.MetaDIToken].(string)
		if token == "BAD" || token == "LOCAL" {
			t.Fatalf("unrelated Inject persisted as NestJS consumer: %#v", edge)
		}
		if token == "GOOD" {
			if owner := basetypes.ToNodeFromID(edge.From); owner.Name != "Good" || edge.Line != 3 {
				t.Fatalf("wrong NestJS consumer owner: %#v", edge)
			}
			seenGood = true
		}
	}
	if !seenGood {
		t.Fatal("missing visible NestJS Inject consumer")
	}
}

// TestTypeScriptNestDispatchRequiresVisibleImport keeps only the imported decorator.
func TestTypeScriptNestDispatchRequiresVisibleImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "NestDispatchShadow.ts") ||
			edge.Meta[basetypes.MetaDispatchDecorator] != "UseGuards" {
			continue
		}
		owner := basetypes.ToNodeFromID(edge.From)
		if owner.TypeName != "Imported" || owner.Name != "handle" || edge.Line != 4 || edge.Meta[basetypes.MetaReceiverType] != "AuthGuard" {
			t.Fatalf("incorrect NestJS dispatch persisted: owner=%+v edge=%#v", owner, edge)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("NestJS dispatch count = %d, want 1", count)
	}
}

// TestTypeScriptNestedNestDecoratorKeepsInnerOwner checks nested class dispatch identity.
func TestTypeScriptNestedNestDecoratorKeepsInnerOwner(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	found, provider := false, false
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !strings.HasSuffix(edge.SourceFile, "NestedNestClass.ts") ||
			edge.Meta[basetypes.MetaDispatchDecorator] != "UseGuards" {
			continue
		}
		owner := basetypes.ToNodeFromID(edge.From)
		if owner.TypeName != "Inner" || owner.Name != "handle" || edge.Line != 6 {
			t.Fatalf("nested NestJS dispatch has wrong owner: %+v, %+v", owner, edge)
		}
		found = true
	}
	if !found {
		t.Fatal("missing inner-class dispatch")
	}
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || edge.Kind != basetypes.EdgeProvides || !strings.HasSuffix(edge.SourceFile, "NestedNestClass.ts") ||
			edge.Meta[basetypes.MetaProvidesFor] != "TOKEN" {
			continue
		}
		if owner := basetypes.ToNodeFromID(edge.From); owner.Name != "Inner" || edge.Line != 9 {
			t.Fatalf("nested provider has wrong owner: %+v", edge)
		}
		provider = true
	}
	if !provider {
		t.Fatal("missing inner-class provider")
	}
}

// TestTypeScriptNestEscapedTokensStayUnconfirmed checks indexed DI evidence.
func TestTypeScriptNestEscapedTokensStayUnconfirmed(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	provided, consumed := 0, 0
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), graph) {
		if edge == nil || !strings.HasSuffix(edge.SourceFile, "NestEscapedToken.ts") {
			continue
		}
		if edge.Kind == basetypes.EdgeProvides && edge.Meta[basetypes.MetaProvidesFor] != nil {
			if edge.Meta[basetypes.MetaProvidesFor] != "PLAIN" || edge.Line != 6 {
				t.Fatalf("unverified provider: %#v", edge)
			}
			provided++
		}
		if edge.Kind == basetypes.EdgeConsumes && edge.Meta[basetypes.MetaDIToken] != nil {
			if edge.Meta[basetypes.MetaDIToken] != "PLAIN" || edge.Line != 11 {
				t.Fatalf("unverified consumer: %#v", edge)
			}
			consumed++
		}
	}
	if provided != 1 || consumed != 1 {
		t.Fatalf("provided=%d consumed=%d, want one PLAIN each", provided, consumed)
	}
}
