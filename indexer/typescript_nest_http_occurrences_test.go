package indexer_test

import (
	"path/filepath"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestTypeScriptNestHTTPKeepsDistinctHandlers checks Phase 1-3 route occurrences.
func TestTypeScriptNestHTTPKeepsDistinctHandlers(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	handlers := map[string]bool{}
	ids := map[string]bool{}
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "NestHttpOccurrences.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/occurrences/items" || node.Meta[basetypes.MetaHTTPMethod] != "GET" {
			t.Fatalf("unexpected Nest HTTP route: %#v", node)
		}
		if names, ok := node.Meta[basetypes.MetaRouteHandlers].([]string); ok && len(names) == 1 {
			handlers[names[0]] = true
		}
		if ids[node.ID] {
			t.Fatalf("duplicate event ID: %s", node.ID)
		}
		ids[node.ID] = true
	}
	if !handlers["firstOccurrence"] || !handlers["secondOccurrence"] || len(handlers) != 2 || len(ids) != 2 {
		t.Fatalf("Nest HTTP handlers=%v ids=%v", handlers, ids)
	}
}

// TestTypeScriptNestHTTPNeedsProviderImport checks indexed decorator provenance.
func TestTypeScriptNestHTTPNeedsProviderImport(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "typescript-render-flow", DefaultConfig())
	count := 0
	for _, node := range graph_testutil.AllNodes(t, t.Context(), graph) {
		if node == nil || filepath.Base(node.FilePath) != "NestHttpImports.ts" || node.Kind != basetypes.KindEvent || node.Meta[basetypes.MetaFramework] != basetypes.FrameworkNestJS || node.Meta[basetypes.MetaEventKind] != basetypes.EventKindRoute {
			continue
		}
		if node.Meta[basetypes.MetaPath] != "/imported/item" {
			t.Fatalf("local decorator claimed NestJS route: %#v", node)
		}
		if handlers, ok := node.Meta[basetypes.MetaRouteHandlers].([]string); !ok || len(handlers) != 1 || handlers[0] != "importedHandler" {
			t.Fatalf("imported route handlers=%#v", node)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("confirmed NestJS HTTP routes=%d, want 1", count)
	}
}
