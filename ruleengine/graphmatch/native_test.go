package graphmatch

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// TestNativePreparation keeps literal slots and every external handler under one public read lease.
func TestNativePreparation(t *testing.T) {
	base := graph_memory.New()
	contract := basetypes.ToNode{NodeKind: basetypes.KindContract, Name: "http::GET::/shared", IsResolved: true}
	read := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Read", QualName: "app.Read", Language: basetypes.LanguageGo, IsResolved: true}
	write := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Write", QualName: "app.Write", Language: basetypes.LanguageGo, IsResolved: true}
	value := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value", Language: basetypes.LanguageGo, IsResolved: true}
	nodes := []*basetypes.Node{
		{ID: contract.ToNodeID(), Name: contract.Name, Kind: basetypes.KindContract},
		{ID: read.ToNodeID(), Name: read.Name, QualName: read.QualName, Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: write.ToNodeID(), Name: write.Name, QualName: write.QualName, Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: value.ToNodeID(), Name: value.Name, Kind: basetypes.KindLocal, Language: basetypes.LanguageGo},
	}
	edges := []*basetypes.Edge{
		{From: read.ToNodeID(), To: value.ToNodeID(), Kind: basetypes.EdgeReturnsTo, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
		{From: value.ToNodeID(), To: write.ToNodeID(), Kind: basetypes.EdgeArgOf, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaArgIndex: 1}},
	}
	for _, id := range []string{"handler-a", "handler-b"} {
		nodes = append(nodes, &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction, Language: basetypes.LanguageGo})
		edges = append(edges, &basetypes.Edge{From: id, To: contract.ToNodeID(), Kind: basetypes.EdgeProvides, Origin: basetypes.OriginASTResolved})
	}
	if err := base.AddBatchContext(t.Context(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	owner, err := queryserv.NewSession(queryserv.SessionConfig{Source: base})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := owner.WithService(t.Context(), func(service *queryserv.Service) error {
		result, err := Prepare(t.Context(), service, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: rule.ModeTF, Sources: []string{"app.Read"}, Sinks: []string{"app.Write"}, Languages: []string{basetypes.LanguageGo}}})
		if err != nil {
			return err
		}
		if len(result.Sources) != 1 || len(result.Sinks) != 1 {
			t.Fatalf("source IDs=%v sink IDs=%v", endpointIDs(result.Sources), endpointIDs(result.Sinks))
		}
		actual := fmt.Sprintf("%s|%v|%s|%v|%v", result.Sources[0].ID, result.Sources[0].ReturnIndexes, result.Sinks[0].ID, result.Sinks[0].ArgumentIndexes, result.Incomplete)
		expected := fmt.Sprintf("%s|[0]|%s|[1]|false", read.ToNodeID(), write.ToNodeID())
		if actual != expected {
			t.Fatalf("bindings=%s; want=%s", actual, expected)
		}
		for _, mode := range []rule.RuleMode{rule.ModeCF, rule.ModeTF} {
			result, err := Prepare(t.Context(), service, Request{Rule: &rule.Rule{Locate: rule.LocateNode, Mode: mode, Sources: []string{"GET"}, Languages: []string{basetypes.LanguageGo}}})
			if err != nil {
				return err
			}
			var contexts []string
			for _, source := range result.Sources {
				if source.Node == nil || source.Owner == nil || len(source.Prefix) != 1 {
					t.Fatalf("invalid endpoint ID=%s", source.ID)
				}
				contexts = append(contexts, fmt.Sprintf("%s|%s|%s|%s|%s", source.ID, source.Node.ID, source.Owner.ID, source.Prefix[0].To, source.Prefix[0].TraversalDirection))
			}
			slices.Sort(contexts)
			expected := []string{"handler-a|" + contract.ToNodeID() + "|handler-a|handler-a|reverse", "handler-b|" + contract.ToNodeID() + "|handler-b|handler-b|reverse"}
			if !slices.Equal(contexts, expected) || result.Incomplete {
				t.Fatalf("mode=%s contexts=%v; want=%v; incomplete=%v", mode, contexts, expected, result.Incomplete)
			}
			identity, err := service.SnapshotIdentity(t.Context())
			if err != nil {
				return err
			}
			selection := result.External[0].Result
			if selection.Catalog.SnapshotIdentity != identity || selection.Relations.SnapshotIdentity != identity || selection.Handlers.SnapshotIdentity != identity {
				t.Fatal("mixed preparation snapshots")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
