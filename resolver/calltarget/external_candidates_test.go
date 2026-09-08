package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveUnresolvedFunctionCandidatesMaterializesCatalogNodes verifies catalog function orchestration.
func TestResolveUnresolvedFunctionCandidatesMaterializesCatalogNodes(t *testing.T) {
	graph := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	if err := graph.AddNodeContext(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	one := basetypes.ExactArity(1)
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, ArgCount: &one,
		To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Open", Language: basetypes.LanguageGo, ArgCount: &one, IsResolved: false}.ToNodeID()}
	ctx := &ResolverContext{context: context.Background(), nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	changed, err := New(graph).resolveUnresolvedFunctionCandidates(ctx, edge, "Open")
	if err != nil || !changed {
		t.Fatalf("resolveUnresolvedFunctionCandidates() = (%t, %v)", changed, err)
	}
	ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if len(ids) == 0 {
		t.Fatalf("function candidate evidence = %#v", edge.Meta)
	}
}

// TestResolveUnresolvedMethodCandidatesMaterializesCatalogNodes verifies catalog method orchestration.
func TestResolveUnresolvedMethodCandidatesMaterializesCatalogNodes(t *testing.T) {
	graph := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	if err := graph.AddNodeContext(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	one := basetypes.ExactArity(1)
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, ArgCount: &one,
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Query", Language: basetypes.LanguageGo, PkgName: "database/sql", ArgCount: &one, IsResolved: false}.ToNodeID(),
		Meta: map[string]any{basetypes.MetaImportPath: "database/sql"}}
	ctx := &ResolverContext{context: context.Background(), nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	changed, err := New(graph).resolveUnresolvedMethodCandidates(ctx, edge, "Query")
	if err != nil || !changed {
		t.Fatalf("resolveUnresolvedMethodCandidates() = (%t, %v)", changed, err)
	}
	ids, _ := edge.Meta[basetypes.MetaCandidateIDs].([]string)
	if len(ids) == 0 {
		t.Fatalf("method candidate evidence = %#v", edge.Meta)
	}
}

// TestExternalCandidateResolversRejectIncompleteInputs verifies adapter guards.
func TestExternalCandidateResolversRejectIncompleteInputs(t *testing.T) {
	resolver := New(graph_memory.New())
	if changed, err := resolver.resolveUnresolvedFunctionCandidates(nil, nil, ""); changed || err != nil {
		t.Fatalf("function invalid input = (%t, %v)", changed, err)
	}
	if changed, err := resolver.resolveUnresolvedMethodCandidates(nil, nil, ""); changed || err != nil {
		t.Fatalf("method invalid input = (%t, %v)", changed, err)
	}
}

// TestApplyCatalogCandidateLimitRecordsNoActiveCandidates verifies pre-materialization overflow handling.
func TestApplyCatalogCandidateLimitRecordsNoActiveCandidates(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, To: "unresolved.Run"}
	if !applyCatalogCandidateLimit(edge, 11, 10, basetypes.ResolverReasonAPIFunctionNameArity) {
		t.Fatal("candidate limit did not change the edge")
	}
	if ids := resolution.ExistingCandidateIDs(edge); len(ids) != 0 || edge.Meta[basetypes.MetaCandidateTotal] != 11 || edge.Meta[basetypes.MetaCandidateLimit] != 10 || edge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusTruncated {
		t.Fatalf("limited edge = %#v", edge)
	}
}
