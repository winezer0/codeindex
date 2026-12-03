package contracts

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type registrySessionStore struct {
	graph_store.Store
	sessions     int
	factSessions int
	active       bool
	failure      error
	reader       func(graph_store.ContextReader) graph_store.ContextReader
	factReader   func(graph_store.ContextFactReader) graph_store.ContextFactReader
}

// WithContextReadSession tracks lease boundaries while preserving the actual backend implementation.
func (s *registrySessionStore) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	s.sessions++
	if s.failure != nil {
		return s.failure
	}
	return s.Store.(graph_store.ContextReadSessionProvider).WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		s.active = true
		defer func() { s.active = false }()
		if s.reader != nil {
			reader = s.reader(reader)
		}
		return fn(reader)
	})
}

// WithContextFactSession tracks narrow fact snapshots while preserving backend isolation.
func (s *registrySessionStore) WithContextFactSession(ctx context.Context, fn func(graph_store.ContextFactReader) error) error {
	s.factSessions++
	if s.failure != nil {
		return s.failure
	}
	return graph_store.WithContextFactSession(ctx, s.Store, func(reader graph_store.ContextFactReader) error {
		s.active = true
		defer func() { s.active = false }()
		if s.factReader != nil {
			reader = s.factReader(reader)
		}
		return fn(reader)
	})
}

type registryFaultReader struct {
	graph_store.ContextReader
	kinds, edges, nodes error
}

type registryFactFaultReader struct {
	graph_store.ContextFactReader
	nodes error
}

type registryPlainWriter struct {
	graph_store.ContextGraphWriter
}

// NodesByKindContext injects registry query failures.
func (r registryFaultReader) NodesByKindContext(ctx context.Context, kind basetypes.NodeKind) ([]*basetypes.Node, error) {
	if r.kinds != nil {
		return nil, r.kinds
	}
	return r.ContextReader.NodesByKindContext(ctx, kind)
}

// AllEdgesContext injects wrapper input edge failures.
func (r registryFaultReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if r.edges != nil {
		return nil, r.edges
	}
	return r.ContextReader.AllEdgesContext(ctx)
}

// AllNodesContext injects wrapper input node failures.
func (r registryFaultReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if r.nodes != nil {
		return nil, r.nodes
	}
	return r.ContextReader.AllNodesContext(ctx)
}

// AllNodesContext injects router fact-snapshot read failures.
func (r registryFactFaultReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if r.nodes != nil {
		return nil, r.nodes
	}
	return r.ContextFactReader.AllNodesContext(ctx)
}

// TestRegistrySessionMaterialization preserves backend parity, callback lifetime and metadata ownership.
func TestRegistrySessionMaterialization(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var base graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, store.Close()) })
				base = store
			}
			caller := contractNode("caller", "http::GET::/original", contractmodel.RoleProvider)
			caller.FilePath, caller.Language = "client.ts", basetypes.LanguageTypeScript
			caller.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath] = "/original"
			wrapper := contractNode("wrapper-contract", "http::GET::/{path}", contractmodel.RoleConsumer)
			wrapper.Meta[basetypes.MetaSymbolID] = "fetch"
			wrapper.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath] = "/{path}"
			fetch := &basetypes.Node{ID: "fetch", Kind: basetypes.KindFunction, Name: "fetch"}
			require.NoError(t, base.AddBatchContext(t.Context(), []*basetypes.Node{caller, wrapper, fetch}, []*basetypes.Edge{
				{From: caller.ID, To: fetch.ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, Line: 1},
			}))
			tracked := &registrySessionStore{Store: base}
			calls := 0
			opts := Options{ReadSourceForNode: func(node *basetypes.Node) ([]byte, bool) {
				calls++
				require.False(t, tracked.active, "source callbacks must not retain a backend read lease")
				node.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath] = "/callback-mutation"
				require.NoError(t, base.AddNodeContext(t.Context(), &basetypes.Node{ID: "after-read", Kind: basetypes.KindFunction}))
				return []byte(`fetch('/users/42')`), true
			}}
			reg, inputs, err := prepareContractRegistry(t.Context(), tracked, opts)
			require.NoError(t, err)
			require.Equal(t, 1, tracked.sessions)
			replacement := graph_store.CloneNode(caller)
			replacement.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath] = "/backend-mutation"
			require.NoError(t, base.AddNodeContext(t.Context(), replacement))
			inlineWrappers(reg, inputs, opts)
			require.Equal(t, 1, calls)
			original, ok := contractByID(reg.All(), "http::GET::/original")
			require.True(t, ok)
			require.Equal(t, "/original", original.Meta[basetypes.MetaPath])
			inlined, ok := contractByID(reg.All(), "http::GET::/users/42")
			require.True(t, ok)
			require.Equal(t, caller.ID, inlined.SymbolID)
			require.Equal(t, "client.ts", inlined.FilePath)
			require.Equal(t, 1, inlined.Line)
			persisted, err := base.GetNodeContext(t.Context(), caller.ID)
			require.NoError(t, err)
			require.Equal(t, "/backend-mutation", persisted.Meta[basetypes.MetaContractMeta].(map[string]any)[basetypes.MetaPath])
		})
	}
}

// TestRegistrySessionFailures propagates every materialization failure before invoking source callbacks.
func TestRegistrySessionFailures(t *testing.T) {
	failure := errors.New("controlled registry read failure")
	for _, stage := range []string{"session", "registry", "edges", "nodes", "cancelled"} {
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
				switch stage {
				case "registry":
					fault.kinds = failure
				case "edges":
					fault.edges = failure
				case "nodes":
					fault.nodes = failure
				}
				return fault
			}
			_, _, err := prepareContractRegistry(ctx, tracked, Options{ReadSourceForNode: func(*basetypes.Node) ([]byte, bool) {
				t.Fatal("source callback invoked during input preparation")
				return nil, false
			}})
			require.ErrorIs(t, err, want)
			require.False(t, tracked.active)
		})
	}
}

// TestRegistrySessionWithoutSource avoids loading unused wrapper inputs.
func TestRegistrySessionWithoutSource(t *testing.T) {
	tracked := &registrySessionStore{Store: graph_memory.New()}
	tracked.reader = func(reader graph_store.ContextReader) graph_store.ContextReader {
		return registryFaultReader{ContextReader: reader, edges: errors.New("unused edges"), nodes: errors.New("unused nodes")}
	}
	reg, inputs, err := prepareContractRegistry(t.Context(), tracked, Options{})
	require.NoError(t, err)
	require.Empty(t, reg.All())
	require.Equal(t, wrapperGraphInputs{}, inputs)
	require.Equal(t, 1, tracked.sessions)
	inlineWrappers(reg, inputs, Options{})
}

// TestRegistryWithoutSessionProvider keeps the generic reader/writer fallback usable.
func TestRegistryWithoutSessionProvider(t *testing.T) {
	base := newContractTestStore([]*basetypes.Node{contractNode("contract", "http::GET::/users", contractmodel.RoleProvider)}, nil)
	writer := registryPlainWriter{ContextGraphWriter: base}
	reg, inputs, err := prepareContractRegistry(t.Context(), writer, Options{ReadSourceForNode: func(*basetypes.Node) ([]byte, bool) { return nil, false }})
	require.NoError(t, err)
	require.Len(t, reg.All(), 1)
	require.Contains(t, inputs.nodes, "contract")
}
