package entrypoint

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeExternalEntryPoint joins persisted native facts under one public Session read pass.
func TestNativeExternalEntryPoint(t *testing.T) {
	graph := graph_memory.New()
	target := basetypes.ToNode{NodeKind: basetypes.KindContract, Name: "http::GET::/users/{p1}", IsResolved: true}
	handler := &basetypes.Node{ID: "handler", Name: "Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{handler, {ID: target.ToNodeID(), Name: target.Name, Kind: basetypes.KindContract}}, []*basetypes.Edge{{From: handler.ID, To: target.ToNodeID(), Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved}}); err != nil {
		t.Fatal(err)
	}
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Source: graph})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := owner.WithService(t.Context(), func(service *queryserv.Service) error {
		identity, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		result, err := Resolve(t.Context(), service, Request{Selector: "/users/:id", Languages: []string{basetypes.LanguageGo}})
		if err != nil {
			return err
		}
		if result.Catalog.SnapshotIdentity != identity || result.Relations.SnapshotIdentity != identity || result.Handlers.SnapshotIdentity != identity || len(result.Entries) != 1 {
			t.Fatalf("entrypoint result=%#v", result)
		}
		entry := result.Entries[0]
		if entry.Source.ID != target.ToNodeID() || entry.Handler.ID != handler.ID || len(entry.Prefix) != 1 || entry.Prefix[0].From != entry.Source.ID || entry.Prefix[0].To != handler.ID || entry.Prefix[0].TraversalDirection != "reverse" || entry.Prefix[0].Origin != basetypes.OriginASTResolved {
			t.Fatalf("entry=%#v", entry)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
