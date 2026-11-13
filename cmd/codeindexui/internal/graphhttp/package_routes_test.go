package graphhttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

type packageRouteProvider struct {
	httpfixture.RouteProvider
	Reader *webStatisticsReader
}

// WithContextReadSession records native scope propagation and supplies real package facts.
func (p *packageRouteProvider) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if p.Reader == nil {
		graph := graph_memory.New()
		for index, sample := range []struct{ workspace, project, pkg string }{
			{"ws", "a", "z/pkg"}, {"ws", "a", "a/pkg"}, {"ws", "a", "z/pkg"}, {"ws", "a", ""},
			{"ws", "b", "outside/pkg"}, {"other", "a", "outside/pkg"},
		} {
			scopeID, err := scope.BuildScopeID(sample.workspace, "repo", sample.project)
			if err != nil {
				return err
			}
			name := fmt.Sprintf("node%d", index)
			id := (basetypes.ToNode{ScopeID: scopeID, NodeKind: basetypes.KindFunction, Name: name, PkgName: sample.pkg, FilePath: "main.go", StartLine: index + 1, Language: basetypes.LanguageGo, IsResolved: true}).ToNodeID()
			if err := graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: name, FilePath: "main.go", StartLine: index + 1, Language: basetypes.LanguageGo,
				PkgName: sample.pkg, WorkspaceID: sample.workspace, RepoPrefix: "repo", ProjectID: sample.project, ScopeID: scopeID}); err != nil {
				return err
			}
		}
		p.Reader = &webStatisticsReader{Graph: graph}
	}
	return fn(p.Reader)
}

func TestPackageOptionsReturnsSortedUniqueNamesForScope(t *testing.T) {
	provider := &packageRouteProvider{}
	if err := provider.WithContextReadSession(t.Context(), func(graph_store.ContextReader) error { return nil }); err != nil {
		t.Fatal(err)
	}
	scopeID, err := scope.BuildScopeID("ws", "repo", "a")
	if err != nil {
		t.Fatal(err)
	}
	response := httpfixture.Serve(testHandler(t, provider), http.MethodGet, "/api/codegraph/packages?workspace_id=ws&scope_id="+scopeID+"&package=ignored", "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result packageListResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !reflect.DeepEqual(result.Packages, []string{"a/pkg", "z/pkg"}) {
		t.Fatalf("packages = %#v, want %#v", result.Packages, []string{"a/pkg", "z/pkg"})
	}
	queries := provider.Reader.nodeQueries
	if len(queries) != 1 || !reflect.DeepEqual(queries[0].WorkspaceIDs, []string{"ws"}) || !reflect.DeepEqual(queries[0].ScopeIDs, []string{scopeID}) || len(queries[0].Packages) != 0 {
		t.Fatalf("node query = %#v, want scoped query without package filter", queries)
	}
}
