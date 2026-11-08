package codeanchor

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeCodeAnchorSession verifies exact ranges and callable ownership on a real borrowed Session.
func TestNativeCodeAnchorSession(t *testing.T) {
	graph := graph_memory.New()
	nodes := []*basetypes.Node{
		{ID: "function", Name: "Handle", QualName: "app.Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 7, EndLine: 10},
		{ID: "value", Name: "input", QualName: "app.Handle.input", Kind: basetypes.KindLocal, Language: basetypes.LanguageGo, FilePath: "main.go", StartLine: 8, EndLine: 8, StartCol: 3, EndCol: 8, Meta: map[string]any{"test_evidence": "preserved"}},
	}
	if err := graph.AddBatchContext(t.Context(), nodes, nil); err != nil {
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
	err = owner.WithService(t.Context(), func(service *queryserv.Service) error {
		snapshot, err := service.SnapshotIdentity(t.Context())
		if err != nil {
			return err
		}
		result, err := Resolve(t.Context(), service, ResolveRequest{Range: SourceRange{FilePath: "main.go", StartLine: 8, EndLine: 8, StartCol: 3, EndCol: 8}})
		if err != nil {
			return err
		}
		if got, want := fmt.Sprintf("%s|%v|%v|%d", result.Status, result.CandidateIDs(), result.Catalog.Truncated, result.EligibleCandidates), "matched|[value function]|false|2"; got != want {
			t.Fatalf("result=%s; want=%s", got, want)
		}
		if result.Catalog.SnapshotIdentity != snapshot || result.Candidates[0].MatchedNode.Meta["test_evidence"] != "preserved" {
			t.Fatalf("evidence=%#v", result)
		}
		if got, want := Bind(result.Candidates[0], rule.EndpointSink), (Binding{MatchedNodeID: "value", TraversalNodeID: "function", CarrierNodeID: "value", Role: rule.EndpointSink, LocationSource: StatusMatched, EvidenceStatus: basetypes.ValueProofCandidate}); !reflect.DeepEqual(got, want) {
			t.Fatalf("binding=%#v; want=%#v", got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
