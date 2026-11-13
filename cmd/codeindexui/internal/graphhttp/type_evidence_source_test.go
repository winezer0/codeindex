package graphhttp

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

// typeEvidenceWorkspace borrows one owner for every request and registers its shutdown.
func typeEvidenceWorkspace(t *testing.T, reader graph_store.ContextReader) *workspace.State {
	t.Helper()
	owner, err := codequery.NewSession(codequery.SessionConfig{Source: httpfixture.WebCatalogSource{Reader: reader}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	state := newWorkspaceState(workspace.Dependencies{})
	state = testWorkspaceState(t, workspace.Connection{Index: &graphapp.PreparedIndex{Queries: owner}})
	return state
}

func TestResolveNodeTypeEvidenceUsesCanonicalQuery(t *testing.T) {
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "value", Kind: basetypes.KindLocal, Language: basetypes.LanguagePython}
	target := &basetypes.Node{ID: "type", Kind: basetypes.KindType, Name: "Service", Language: basetypes.LanguagePython}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{source, target}, []*basetypes.Edge{{
		From: source.ID, To: target.ID, Kind: basetypes.EdgeTypeCandidate,
		Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceConstructorDataflow},
	}}); err != nil {
		t.Fatal(err)
	}
	views, err := resolveNodeTypeEvidence(t.Context(), typeEvidenceWorkspace(t, graph), source.ID)
	if err != nil || len(views) != 1 || len(views[0].Result.Effective) != 1 || views[0].Result.Effective[0].Target.ID != target.ID {
		t.Fatalf("views = %#v, err = %v", views, err)
	}
}

func TestResolveNodeTypeEvidenceIncludesEveryReturnPosition(t *testing.T) {
	graph := graph_memory.New()
	callable := &basetypes.Node{ID: "callable", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython}
	target := &basetypes.Node{ID: "type", Kind: basetypes.KindType, Name: "Service", Language: basetypes.LanguagePython}
	edges := []*basetypes.Edge{
		{From: callable.ID, To: target.ID, Kind: basetypes.EdgeReturns, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
		{From: callable.ID, To: target.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReturn), basetypes.MetaReturnPosition: 2, basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceLSP}},
	}
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{callable, target}, edges); err != nil {
		t.Fatal(err)
	}
	views, err := resolveNodeTypeEvidence(t.Context(), typeEvidenceWorkspace(t, graph), callable.ID)
	if err != nil || len(views) != 2 || views[0].ReturnPosition != 0 || views[1].ReturnPosition != 2 {
		t.Fatalf("views = %#v, err = %v", views, err)
	}
}
