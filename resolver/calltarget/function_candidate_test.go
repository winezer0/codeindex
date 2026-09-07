package calltarget

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveAllKeepsNameOnlyStandardFunctionsAsCandidates verifies bounded cross-language recall.
func TestResolveAllKeepsNameOnlyStandardFunctionsAsCandidates(t *testing.T) {
	tests := []struct {
		name     string
		language string
		symbol   string
	}{
		{name: "go", language: basetypes.LanguageGo, symbol: "Command"},
		{name: "python", language: basetypes.LanguagePython, symbol: "system"},
		{name: "typescript", language: basetypes.LanguageTypeScript, symbol: "exec"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newTestStore()
			caller := makeNode("caller", basetypes.KindFunction, "Caller", "app/main", "app")
			caller.Language = tt.language
			one := basetypes.ExactArity(1)
			edge := &basetypes.Edge{
				From: caller.ID,
				To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: tt.symbol, Language: tt.language, ArgCount: &one, IsResolved: false}.ToNodeID(),
				Kind: basetypes.EdgeCalls, ArgCount: &one, ResolutionState: basetypes.ResolutionUnresolved,
			}
			if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller}, []*basetypes.Edge{edge}); err != nil {
				t.Fatal(err)
			}
			mustResolveAll(t, New(store))
			got := findCallEdge(store, caller.ID)
			ids := resolution.ExistingCandidateIDs(got)
			if got == nil || basetypes.IsResolvedTarget(got.To) || len(ids) == 0 || len(ids) > maxCatalogFunctionCandidates {
				t.Fatalf("candidate outcome = %#v, IDs = %v", got, ids)
			}
			if got.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusActive {
				t.Fatalf("candidate status = %v", got.Meta[basetypes.MetaCandidateStatus])
			}
			for _, id := range ids {
				node, err := store.GetNodeContext(context.Background(), id)
				if err != nil || node == nil || node.QualName == "" {
					t.Fatalf("candidate node %q has no qualified name: node=%#v err=%v", id, node, err)
				}
				if parsed := basetypes.ToNodeFromID(node.ID); parsed.QualName != node.QualName {
					t.Fatalf("candidate ID qualified name = %q, node = %q", parsed.QualName, node.QualName)
				}
			}
		})
	}
}

// TestResolveAllDoesNotReplaceStructuredStandardFunctionWithNameCandidate verifies fallback precedence.
func TestResolveAllDoesNotReplaceStructuredStandardFunctionWithNameCandidate(t *testing.T) {
	store := newTestStore()
	caller := makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "main")
	caller.Language = basetypes.LanguageGo
	two := basetypes.ExactArity(2)
	edge := &basetypes.Edge{
		From: caller.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "ListenAndServe", PkgName: "net/http", Language: basetypes.LanguageGo, ArgCount: &two, IsResolved: false}.ToNodeID(),
		Kind: basetypes.EdgeCalls, ArgCount: &two, ResolutionState: basetypes.ResolutionUnresolved,
		Meta: map[string]any{basetypes.MetaImportPath: "net/http"},
	}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	mustResolveAll(t, New(store))
	got := findCallEdge(store, caller.ID)
	if got == nil || got.Meta[basetypes.MetaCandidateStatus] == basetypes.CandidateStatusActive {
		t.Fatalf("structured call retained name-only candidate metadata: %#v", got)
	}
}
