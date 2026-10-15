package graph_store_test

import (
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// TestArgumentSlotsBackendParity preserves distinct slots before callee parameter resolution.
func TestArgumentSlotsBackendParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store memstore.ContextStore = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "arguments.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Error(err)
					}
				})
				store = db
			}
			from := basetypes.ToNode{NodeKind: basetypes.KindParam, Name: "value", IsResolved: true}.ToNodeID()
			to := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "consume", IsResolved: true}.ToNodeID()
			for _, node := range []*basetypes.Node{{ID: from, Name: "value", Kind: basetypes.KindParam}, {ID: to, Name: "consume", Kind: basetypes.KindFunction}} {
				if err := store.AddNodeContext(t.Context(), node); err != nil {
					t.Fatal(err)
				}
			}
			for _, slot := range []int{1, 2, 1} {
				edge := &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeArgOf, Line: 3, SourceCol: 2, Meta: map[string]any{basetypes.MetaArgIndex: slot}}
				if err := store.AddEdgeContext(t.Context(), edge); err != nil {
					t.Fatal(err)
				}
			}
			edges, err := store.GetOutEdgesContext(t.Context(), from)
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for _, edge := range edges {
				seen[basetypes.EdgeRelationIdentity(edge)] = true
			}
			if len(edges) != 2 || !seen["argument:1"] || !seen["argument:2"] {
				t.Fatalf("slot identities=%v edges=%d", seen, len(edges))
			}
		})
	}
}
