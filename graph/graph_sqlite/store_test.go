package graph_sqlite_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/storetest"
	"github.com/winezer0/parser/basetypes"
)

func TestSQLiteStoreConformance(t *testing.T) {
	storetest.RunConformance(t, func(t *testing.T) graph_store.Store {
		dir := t.TempDir()
		s, err := graph_sqlite.Open(filepath.Join(dir, "test.sqlite"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	})
}

// TestNodeSourceRoundTrip verifies that node structured source persists independently of Meta.
func TestNodeSourceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := graph_sqlite.Open(filepath.Join(dir, "source.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	s.AddNode(&basetypes.Node{ID: "external", Kind: basetypes.KindFunction, Name: "external", Source: basetypes.SourceDep, Meta: map[string]any{basetypes.MetaSource: basetypes.SourceLocal}})
	got := s.GetNode("external")
	if got == nil || got.Source != basetypes.SourceDep {
		t.Fatalf("Node.Source = %v, want %q", got, basetypes.SourceDep)
	}
	if !basetypes.IsExternalSource(got.Source) {
		t.Fatalf("Node.Source external classification = false, want true")
	}
	if got.Meta[basetypes.MetaSource] != basetypes.SourceLocal {
		t.Fatalf("MetaSource = %v, want conflicting local metadata preserved as non-authoritative", got.Meta[basetypes.MetaSource])
	}
}
