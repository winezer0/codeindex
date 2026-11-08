package queryserv

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestResolveSymbolCandidatesAdaptsGoPointerReceiver(t *testing.T) {
	service := endpointResolutionService(t, &basetypes.Node{
		ID: "query-context", Kind: basetypes.KindMethod, Name: "QueryContext",
		QualName: "database/sql.DB.QueryContext", PkgName: "database/sql", TypeName: "DB",
		Language: basetypes.LanguageGo,
	})
	result, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{
		Query: "database/sql.(*DB).QueryContext", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResolutionState != toolscontract.SymbolResolutionStateExact || len(result.Candidates) != 1 || !result.Candidates[0].QualifiedIdentity {
		t.Fatalf("resolution=%+v, want one exact qualified Go method", result)
	}
}

func TestResolveSymbolCandidatesDistinguishesAbsentAPIAndLanguage(t *testing.T) {
	service := endpointResolutionService(t, &basetypes.Node{
		ID: "command", Kind: basetypes.KindFunction, Name: "Command",
		QualName: "os/exec.Command", PkgName: "os/exec", Language: basetypes.LanguageGo,
	})
	unused, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{
		Query: "os/exec.CommandContext", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo},
	})
	if err != nil {
		t.Fatal(err)
	}
	if unused.ResolutionState != toolscontract.SymbolResolutionStateNoMatch || len(unused.Candidates) != 0 {
		t.Fatalf("unused API resolution=%+v, want no_match", unused)
	}

	wrongLanguage, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{
		Query: "os/exec.Command", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguagePython},
	})
	if err != nil {
		t.Fatal(err)
	}
	if wrongLanguage.ResolutionState != toolscontract.SymbolResolutionStateNoMatch || len(wrongLanguage.Candidates) != 0 {
		t.Fatalf("wrong-language resolution=%+v, want no_match", wrongLanguage)
	}
}

func TestResolveSymbolCandidatesRejectsUnknownLanguageWhenConstrained(t *testing.T) {
	service := endpointResolutionService(t, &basetypes.Node{
		ID: "unknown-language-command", Kind: basetypes.KindFunction, Name: "Command",
		QualName: "os/exec.Command", PkgName: "os/exec",
	})
	result, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{
		Query: "os/exec.Command", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResolutionState != toolscontract.SymbolResolutionStateNoMatch || len(result.Candidates) != 0 {
		t.Fatalf("unknown-language resolution=%+v, want no_match", result)
	}
}

func TestResolveSymbolCandidatesKeepsSameBareNamesUnbound(t *testing.T) {
	service := endpointResolutionService(t,
		&basetypes.Node{ID: "http-handle", Kind: basetypes.KindMethod, Name: "Handle", QualName: "net/http.ServeMux.Handle", PkgName: "net/http", TypeName: "ServeMux", Language: basetypes.LanguageGo},
		&basetypes.Node{ID: "app-handle", Kind: basetypes.KindMethod, Name: "Handle", QualName: "example/mux.Router.Handle", PkgName: "example/mux", TypeName: "Router", Language: basetypes.LanguageGo},
	)
	result, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{Query: "Handle", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResolutionState != toolscontract.SymbolResolutionStateAmbiguous || len(result.Candidates) != 2 {
		t.Fatalf("bare-name resolution=%+v, want two ambiguous candidates", result)
	}
	for _, candidate := range result.Candidates {
		if candidate.IdentityConstrained || candidate.QualifiedIdentity {
			t.Fatalf("bare candidate unexpectedly carries endpoint identity: %+v", candidate)
		}
	}
}

func TestResolveSymbolCandidatesReturnsPackageConstrainedCandidate(t *testing.T) {
	service := endpointResolutionService(t, &basetypes.Node{
		ID: "command-candidate", Kind: basetypes.KindFunction, Name: "Command",
		QualName: "os/exec.CommandAlias", PkgName: "os/exec", Language: basetypes.LanguageGo,
	})
	result, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{
		Query: "os/exec.Command", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResolutionState != toolscontract.SymbolResolutionStateConstrainedCandidates || len(result.Candidates) != 1 || !result.Candidates[0].IdentityConstrained || result.Candidates[0].QualifiedIdentity {
		t.Fatalf("resolution=%+v, want one package-constrained candidate", result)
	}
}

func TestResolveSymbolCandidatesReportsTruncation(t *testing.T) {
	service := endpointResolutionService(t,
		&basetypes.Node{ID: "command-a", Kind: basetypes.KindFunction, Name: "Command", Language: basetypes.LanguageGo},
		&basetypes.Node{ID: "command-b", Kind: basetypes.KindFunction, Name: "Command", Language: basetypes.LanguageGo},
	)
	result, err := service.ResolveSymbolCandidates(context.Background(), toolscontract.ResolveSymbolCandidatesRequest{Query: "Command", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.ResolutionState != toolscontract.SymbolResolutionStateIncomplete || !result.Truncated || result.CandidateCount != 2 {
		t.Fatalf("resolution=%+v, want incomplete two-candidate result", result)
	}
}

func endpointResolutionService(t *testing.T, nodes ...*basetypes.Node) *Service {
	t.Helper()
	graph := graph_memory.New()
	for _, node := range nodes {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	return service
}
