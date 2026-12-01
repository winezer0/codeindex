package contracts

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type routerSessionStore struct {
	*registrySessionStore
	graph_store.ContextGraphRewriter
}

// TestRouterInputSessionParity preserves scoped paths, projection writes and callback lifetime.
func TestRouterInputSessionParity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			base := incrementalRouterStore(t, backend)
			route := contractNode("route", "http::GET::/users", contractmodel.RoleProvider)
			route.FilePath, route.RepoPrefix = "routes.go", "repo"
			meta := route.Meta[basetypes.MetaContractMeta].(map[string]any)
			meta[basetypes.MetaFramework] = basetypes.FrameworkGin
			meta[basetypes.MetaRouterSymbol], meta[basetypes.MetaRouterScopeID] = "api", "setup"
			duplicate := contractNode("duplicate", "http::POST::/users", contractmodel.RoleConsumer)
			duplicate.FilePath, duplicate.RepoPrefix = route.FilePath, route.RepoPrefix
			foreign := contractNode("foreign", "http::GET::/foreign", contractmodel.RoleConsumer)
			foreign.FilePath, foreign.RepoPrefix = "foreign.go", "other"
			group := routerFactNode("api", "root", "/v1")
			group.RepoPrefix = route.RepoPrefix
			require.NoError(t, base.AddBatchContext(t.Context(), []*basetypes.Node{route, duplicate, foreign, group}, nil))
			registry, err := BuildRegistry(t.Context(), base, route.RepoPrefix)
			require.NoError(t, err)
			tracked := &routerSessionStore{registrySessionStore: &registrySessionStore{Store: base}, ContextGraphRewriter: base.(graph_store.ContextGraphRewriter)}
			var called []string
			opts := Options{RepoPrefix: route.RepoPrefix, ReadSourceForPath: func(path string) []byte {
				require.False(t, tracked.active)
				persisted, readErr := base.GetNodeContext(t.Context(), route.ID)
				require.NoError(t, readErr)
				require.Equal(t, "/v1/users", persisted.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath])
				require.NoError(t, base.AddNodeContext(t.Context(), &basetypes.Node{ID: "callback-write", Kind: basetypes.KindFunction}))
				called = append(called, path)
				return nil
			}}
			paths, err := resolveRouterContexts(t.Context(), tracked, registry, opts)
			require.NoError(t, err)
			require.Equal(t, []string{"routes.go"}, paths)
			require.Equal(t, 1, tracked.sessions)
			freshPaths, err := scanFilePaths(t.Context(), base, route.RepoPrefix)
			require.NoError(t, err)
			require.Equal(t, freshPaths, paths)
			joinPrefixes(registry, paths, opts)
			require.Equal(t, paths, called)
			require.Equal(t, 1, tracked.sessions)
		})
	}
}

// TestRouterInputSessionFailures propagates lease, node and path-query failures.
func TestRouterInputSessionFailures(t *testing.T) {
	failure := errors.New("controlled router input failure")
	for _, stage := range []string{"session", "nodes", "paths", "cancelled"} {
		t.Run(stage, func(t *testing.T) {
			tracked := &registrySessionStore{Store: graph_memory.New()}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := failure
			if stage == "session" {
				tracked.failure = failure
			}
			if stage == "cancelled" {
				cancel()
				want = context.Canceled
			}
			tracked.reader = func(reader graph_store.ContextReader) graph_store.ContextReader {
				fault := registryFaultReader{ContextReader: reader}
				if stage == "nodes" {
					fault.nodes = failure
				}
				if stage == "paths" {
					fault.kinds = failure
				}
				return fault
			}
			_, err := prepareRouterContextInputs(ctx, tracked, Options{ReadSourceForPath: func(string) []byte {
				t.Fatal("input preparation invoked source callback")
				return nil
			}})
			require.ErrorIs(t, err, want)
			require.False(t, tracked.active)
		})
	}
}

// TestRouterInputsWithoutSourceOrProvider preserves optional callbacks and generic writer support.
func TestRouterInputsWithoutSourceOrProvider(t *testing.T) {
	base := newContractTestStore([]*basetypes.Node{contractNode("route", "http::GET::/users", contractmodel.RoleProvider)}, nil)
	tracked := &registrySessionStore{Store: base}
	tracked.reader = func(reader graph_store.ContextReader) graph_store.ContextReader {
		return registryFaultReader{ContextReader: reader, kinds: errors.New("unused path query")}
	}
	inputs, err := prepareRouterContextInputs(t.Context(), tracked, Options{})
	require.NoError(t, err)
	require.Nil(t, inputs.paths)
	joinPrefixes(contractmodel.NewRegistry(), nil, Options{})
	inputs, err = prepareRouterContextInputs(t.Context(), registryPlainWriter{ContextGraphWriter: base}, Options{ReadSourceForPath: func(string) []byte { return nil }})
	require.NoError(t, err)
	require.Equal(t, []string{"app.go"}, inputs.paths)
}
