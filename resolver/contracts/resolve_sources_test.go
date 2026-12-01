package contracts

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// TestInlineWrappersUsesCallerSource verifies concrete consumers retain their callsite identity.
func TestInlineWrappersUsesCallerSource(t *testing.T) {
	for _, readable := range []bool{true, false} {
		t.Run(map[bool]string{true: "readable", false: "unavailable"}[readable], func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "load", FilePath: "client.ts", Language: basetypes.LanguageTypeScript}
			callee := &basetypes.Node{ID: "fetch", Kind: basetypes.KindFunction, Name: "fetch"}
			store := newContractTestStore([]*basetypes.Node{caller, callee}, []*basetypes.Edge{{From: caller.ID, To: callee.ID, Kind: basetypes.EdgeCalls, Line: 1}})
			registry := contractmodel.NewRegistry()
			registry.Add(contractmodel.Contract{ID: "wrapper", Type: contractmodel.ContractHTTP, Role: contractmodel.RoleConsumer,
				SymbolID: callee.ID, Meta: map[string]any{basetypes.MetaPath: "/{path}"}})
			inputs, err := readWrapperGraphInputs(context.Background(), store)
			require.NoError(t, err)
			inlineWrappers(registry, inputs, Options{ReadSourceForNode: func(node *basetypes.Node) ([]byte, bool) {
				require.Equal(t, caller.ID, node.ID)
				return []byte(`fetch('/users/42')`), readable
			}})
			contracts := registry.ByFile(caller.FilePath)
			if !readable {
				require.Empty(t, contracts)
				return
			}
			require.Len(t, contracts, 1)
			require.Equal(t, contractmodel.Contract{ID: "http::GET::/users/42", Type: contractmodel.ContractHTTP,
				Role: contractmodel.RoleConsumer, SymbolID: caller.ID, FilePath: caller.FilePath, Line: 1,
				Meta: map[string]any{basetypes.MetaPath: "/users/42", basetypes.MetaFramework: basetypes.FrameworkInlinedWrapper, basetypes.MetaWrapper: callee.ID}, Origin: basetypes.OriginTextMatched}, contracts[0])
		})
	}
}

// TestJoinPrefixesReadsDistinctContractFiles verifies source callbacks and canonical route updates.
func TestJoinPrefixesReadsDistinctContractFiles(t *testing.T) {
	first := contractNode("first", "http::GET::/users", contractmodel.RoleProvider)
	second := contractNode("second", "http::POST::/users", contractmodel.RoleProvider)
	first.FilePath, second.FilePath = "routes.py", "routes.py"
	store := newContractTestStore([]*basetypes.Node{first, second}, nil)
	registry := contractmodel.NewRegistry()
	registry.Add(contractmodel.Contract{ID: "http::GET::/users", NodeID: "route-target", Type: contractmodel.ContractHTTP, FilePath: "routes.py", Line: 2,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"}})
	peer := contractmodel.Contract{ID: "http::GET::/users", NodeID: "sibling-target", Type: contractmodel.ContractHTTP, FilePath: "other.py", Line: 1,
		Meta: map[string]any{basetypes.MetaPath: "/users", basetypes.MetaMethod: "GET"}}
	registry.Add(peer)
	var paths []string
	opts := Options{ReadSourceForPath: func(path string) []byte {
		paths = append(paths, path)
		return []byte("api = APIRouter(prefix=\"/api\")\n@api.get(\"/users\")\ndef users(): pass")
	}}
	inputs, err := prepareRouterContextInputs(context.Background(), store, opts)
	require.NoError(t, err)
	joinPrefixes(registry, inputs.paths, opts)
	require.Equal(t, []string{"routes.py"}, paths)
	got := registry.ByFile("routes.py")
	require.Len(t, got, 1)
	require.Equal(t, "http::GET::/api/users", got[0].ID)
	require.Equal(t, "/api/users", got[0].Meta[basetypes.MetaPath])
	require.Equal(t, []contractmodel.Contract{peer}, registry.ByFile(peer.FilePath))
}

// TestResolveRejectsInvalidContext preserves cancellation before any graph mutation.
func TestResolveRejectsInvalidContext(t *testing.T) {
	_, err := Resolve(nil, Options{})
	require.NoError(t, err)
	store := newContractTestStore(nil, nil)
	_, err = Resolve(store, Options{})
	require.ErrorIs(t, err, graph_store.ErrNilContext)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = Resolve(store, Options{Context: ctx})
	require.ErrorIs(t, err, context.Canceled)
}
