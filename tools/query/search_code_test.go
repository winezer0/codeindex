package query

import (
	"context"
	"testing"

	toolscontract "github.com/winezer0/codeindex/tools/contract"
)

func TestSearchCodeExpandsIdentifierTerms(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchCode(context.Background(), toolscontract.SearchCodeRequest{Query: "run_command", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].Node.Name != "RunCommand" {
		t.Fatalf("hits = %+v, want RunCommand first", hits)
	}
	if len(hits[0].MatchedTerms) < 2 {
		t.Fatalf("matched terms = %v, want identifier expansion", hits[0].MatchedTerms)
	}
}

func TestSearchCodeAppliesFilters(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchCode(context.Background(), toolscontract.SearchCodeRequest{Query: "Handle", Language: "python"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 0 {
		t.Fatalf("hits = %+v, want no cross-language result", hits)
	}
}
