package graph_sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// sessionArguments supplies deterministic inputs for every forwarding method in the reader surface.
func sessionArguments(method reflect.Method, codeScope scope.CodeScope, node *basetypes.Node) []reflect.Value {
	args := make([]reflect.Value, method.Type.NumIn()-1)
	for i := 1; i < method.Type.NumIn(); i++ {
		typ := method.Type.In(i)
		var value any
		switch typ {
		case reflect.TypeOf((*context.Context)(nil)).Elem():
			value = context.Background()
		case reflect.TypeOf(codeScope):
			value = codeScope
		case reflect.TypeOf(graph_store.ImportBindingPageQuery{}):
			value = graph_store.ImportBindingPageQuery{Limit: 10}
		case reflect.TypeOf(graph_store.AdjacencyQuery{}):
			value = graph_store.AdjacencyQuery{NodeIDs: []string{node.ID}, Kinds: []basetypes.EdgeKind{basetypes.EdgeCalls}}
		case reflect.TypeOf(basetypes.KindFunction):
			value = basetypes.KindFunction
		case reflect.TypeOf(basetypes.EdgeCalls):
			value = basetypes.EdgeCalls
		case reflect.TypeOf(""):
			value = node.ID
			if strings.Contains(method.Name, "QualName") || strings.Contains(method.Name, "ByName") {
				value = node.Name
			}
			if method.Name == "GetFileNodesContext" || strings.Contains(method.Name, "ImportBinding") {
				value = node.FilePath
			}
			if method.Name == "GetRepoIndexStateContext" {
				value = codeScope.ScopeID
			}
		case reflect.TypeOf([]string{}):
			value = []string{node.ID}
			if strings.Contains(method.Name, "QualNames") || strings.Contains(method.Name, "ByNames") {
				value = []string{node.Name}
			}
		case reflect.TypeOf(int(0)):
			value = 100
		default:
			args[i-1] = reflect.Zero(typ)
			continue
		}
		args[i-1] = reflect.ValueOf(value)
	}
	return args
}

// TestReadSessionSurfaceParity checks every exported forwarding method and all lifecycle guards.
func TestReadSessionSurfaceParity(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "surface.sqlite"))
	require.NoError(t, err)
	defer s.Close()
	codeScope := testEvictScope("repo")
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Handle", QualName: "Handle", FilePath: "main.go", ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID}
	node.InitNodeID()
	require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{node}, []*basetypes.Edge{{From: node.ID, To: node.ID, Kind: basetypes.EdgeCalls}}))
	require.NoError(t, s.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: codeScope.ScopeID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
	binding := graph_store.ImportBinding{Language: basetypes.LanguageGo, FilePath: "main.go", ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "pkg", ImportSiteID: "site", BindingKind: basetypes.ImportBindingKindNamed, ResolutionSource: basetypes.ImportBindingSourceParserHeuristic}
	require.NoError(t, s.ReplaceImportBindingsInScopeContext(t.Context(), codeScope, "main.go", []graph_store.ImportBinding{binding}))
	var reader *readSessionReader
	require.NoError(t, s.WithContextReadSession(t.Context(), func(view graph_store.ContextReader) error {
		reader = view.(*readSessionReader)
		typ := reflect.TypeOf(reader)
		for i := 0; i < typ.NumMethod(); i++ {
			method := typ.Method(i)
			t.Run(method.Name, func(t *testing.T) {
				args := sessionArguments(method, codeScope, node)
				got := reflect.ValueOf(reader).MethodByName(method.Name).Call(args)
				want := reflect.ValueOf(s).MethodByName(method.Name).Call(args)
				for index := range got {
					require.Equal(t, want[index].Interface(), got[index].Interface())
				}
				canceled, cancel := context.WithCancel(t.Context())
				cancel()
				args[0] = reflect.ValueOf(canceled)
				got = reflect.ValueOf(reader).MethodByName(method.Name).Call(args)
				require.ErrorIs(t, got[len(got)-1].Interface().(error), context.Canceled)
				args[0] = reflect.Zero(method.Type.In(1))
				got = reflect.ValueOf(reader).MethodByName(method.Name).Call(args)
				require.ErrorIs(t, got[len(got)-1].Interface().(error), graph_store.ErrNilContext)
			})
		}
		return nil
	}))
	typ := reflect.TypeOf(reader)
	for i := 0; i < typ.NumMethod(); i++ {
		method := typ.Method(i)
		got := reflect.ValueOf(reader).MethodByName(method.Name).Call(sessionArguments(method, codeScope, node))
		require.ErrorIs(t, got[len(got)-1].Interface().(error), graph_store.ErrContextReadSessionClosed, method.Name)
	}
	require.NoError(t, s.Close())
	for i := 0; i < typ.NumMethod(); i++ {
		method := typ.Method(i)
		if method.Name == "ProjectionRevisionContext" || method.Name == "EdgeIdentityRevisionsContext" || method.Name == "VerifyEdgeIdentitiesContext" {
			continue
		}
		t.Run("closed_backend/"+method.Name, func(t *testing.T) {
			got := reflect.ValueOf(s).MethodByName(method.Name).Call(sessionArguments(method, codeScope, node))
			err, ok := got[len(got)-1].Interface().(error)
			require.True(t, ok, "closed backend must return an error")
			require.ErrorContains(t, err, "closed")
		})
	}
}
