package chaindedup

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestRetainEntriesMergesEquivalentRouteEventIntoContract preserves authoritative entry aliases.
func TestRetainEntriesMergesEquivalentRouteEventIntoContract(t *testing.T) {
	candidates := []EntryCandidate{
		{RootID: "event", RootKind: basetypes.KindEvent, FilePath: "main.go", Line: 8, Nodes: []string{"event", "handler", "sink"}, Edges: []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls)}, StableKey: "event", BindingKey: "http\x00ANY\x00/exec\x00handler"},
		{RootID: "contract", RootKind: basetypes.KindContract, FilePath: "main.go", Line: 8, Nodes: []string{"contract", "handler", "sink"}, Edges: []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls)}, StableKey: "contract", BindingKey: "http\x00ANY\x00/exec\x00handler", Canonical: true},
	}
	result := RetainEntries(candidates)
	if len(result) != 1 || result[0].Primary != 1 || len(result[0].Alternatives) != 1 || result[0].Alternatives[0] != 0 {
		t.Fatalf("RetainEntries() = %+v", result)
	}
}

// TestRetainEntriesPreservesDistinctRoutesAndCLIEntries keeps independent entry bindings.
func TestRetainEntriesPreservesDistinctRoutesAndCLIEntries(t *testing.T) {
	candidates := []EntryCandidate{
		{RootKind: basetypes.KindContract, FilePath: "main.go", Line: 8, Nodes: []string{"contract", "handler", "sink"}, Edges: []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls)}, StableKey: "contract", BindingKey: "http\x00GET\x00/a\x00handler", Canonical: true},
		{RootKind: basetypes.KindEvent, FilePath: "main.go", Line: 9, Nodes: []string{"event", "handler", "sink"}, Edges: []string{string(basetypes.EdgeRouteToHandler), string(basetypes.EdgeCalls)}, StableKey: "event", BindingKey: "http\x00GET\x00/b\x00handler"},
		{RootKind: basetypes.KindFunction, FilePath: "main.go", Line: 5, Nodes: []string{"main", "handler", "sink"}, Edges: []string{string(basetypes.EdgeCalls), string(basetypes.EdgeCalls)}, StableKey: "main"},
	}
	if result := RetainEntries(candidates); len(result) != 3 {
		t.Fatalf("RetainEntries() = %+v, want three distinct entries", result)
	}
}

// TestRetainEntriesPreservesEventForNonCanonicalContract avoids promoting unresolved routes.
func TestRetainEntriesPreservesEventForNonCanonicalContract(t *testing.T) {
	candidates := []EntryCandidate{
		{RootKind: basetypes.KindContract, FilePath: "main.go", Line: 8, Nodes: []string{"contract", "handler"}, Edges: []string{string(basetypes.EdgeRouteToHandler)}, BindingKey: "binding"},
		{RootKind: basetypes.KindEvent, FilePath: "main.go", Line: 8, Nodes: []string{"event", "handler"}, Edges: []string{string(basetypes.EdgeRouteToHandler)}, BindingKey: "binding"},
	}
	if result := RetainEntries(candidates); len(result) != 2 {
		t.Fatalf("RetainEntries() = %+v, want unresolved contract and event", result)
	}
}
