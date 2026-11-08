package endpoint

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeEndpointSession exercises public resolution and catalogs through one real owner.
func TestNativeEndpointSession(t *testing.T) {
	graph := graph_memory.New()
	for _, node := range []*basetypes.Node{
		{ID: "query", Name: "Query", QualName: "database/sql.DB.Query", PkgName: "database/sql", TypeName: "DB", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo},
		{ID: "a-handle", Name: "Handle", QualName: "a.Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: "b-handle", Name: "Handle", QualName: "b.Handle", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
		{ID: "handler", Name: "ServeHTTP", QualName: "app.Handler.ServeHTTP", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo},
		{ID: "handler-file", Name: "Handler", QualName: "app.Handler", Kind: basetypes.KindFile, Language: basetypes.LanguageGo},
		{ID: "command", Name: "Command", QualName: "os/exec.CommandAlias", PkgName: "os/exec", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo},
	} {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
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
	for _, test := range []struct {
		name     string
		request  Request
		expected string
	}{
		{name: "pointer_receiver", request: Request{Selector: "database/sql.(*DB).Query", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}}, expected: "exact|[query]|[query]|false"},
		{name: "unused_api", request: Request{Selector: "database/sql.(*DB).QueryContext", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}}, expected: "no_match|[]|[]|false"},
		{name: "same_name", request: Request{Selector: "Handle"}, expected: "ambiguous|[]|[a-handle b-handle]|true"},
		{name: "constrained_alias", request: Request{Selector: "os/exec.Command", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguageGo}}, expected: "constrained_candidates|[command]|[command]|false"},
		{name: "wrong_language", request: Request{Selector: "database/sql.(*DB).Query", Scope: toolscontract.ScopeFilter{Language: basetypes.LanguagePython}}, expected: "no_match|[]|[]|false"},
		{name: "glob_callable", request: Request{Selector: "*Handler*"}, expected: "constrained_candidates|[handler]|[handler]|false"},
		{name: "regex", request: Request{Selector: `^app\.Handler\..*$`}, expected: "constrained_candidates|[handler]|[handler]|false"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := owner.WithService(context.Background(), func(service *queryserv.Service) error {
				result, err := Resolve(context.Background(), service, test.request)
				if err != nil {
					return err
				}
				selected, suggested := make([]string, 0), make([]string, 0)
				for _, candidate := range result.Candidates {
					selected = append(selected, candidate.Node.ID)
				}
				for _, candidate := range result.Resolution.Candidates {
					suggested = append(suggested, candidate.Node.ID)
				}
				actual := fmt.Sprintf("%s|%v|%v|%v", result.Resolution.ResolutionState, selected, suggested, result.Incomplete)
				if actual != test.expected {
					t.Fatalf("result = %q; want %q", actual, test.expected)
				}
				if test.name == "glob_callable" && !reflect.DeepEqual(result.Candidates, []toolscontract.SymbolCandidate{{
					Node:        toolscontract.NodeInfo{ID: "handler", Name: "ServeHTTP", QualName: "app.Handler.ServeHTTP", Kind: basetypes.KindMethod, Language: basetypes.LanguageGo, AccessScopeState: basetypes.AccessScopeStateComplete},
					MatchReason: patternMatchReason, IdentityConstrained: true,
				}}) {
					t.Fatalf("candidate evidence = %#v", result.Candidates)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
