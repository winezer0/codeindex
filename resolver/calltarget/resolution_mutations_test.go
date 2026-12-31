package calltarget

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// promotedMutationFixture supplies canonical identities and explicit receiver evidence.
func promotedMutationFixture(t testing.TB) ([]*basetypes.Node, []*basetypes.Edge) {
	t.Helper()
	caller := builtinBoundaryNode(t, "Caller", "main.go", basetypes.LanguageGo, basetypes.KindFunction)
	owner := builtinBoundaryNode(t, "Worker", "main.go", basetypes.LanguageGo, basetypes.KindType)
	target := builtinBoundaryNode(t, "Execute", "main.go", basetypes.LanguageGo, basetypes.KindMethod)
	target.TypeName = owner.Name
	target.InitNodeID()
	meta := func() map[string]any {
		return map[string]any{
			basetypes.MetaOccurrenceID:     "execute:12:7",
			basetypes.MetaReceiverType:     owner.Name,
			basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped,
		}
	}
	existing := &basetypes.Edge{
		From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Line: 12, SourceCol: 7,
		Origin: basetypes.OriginASTResolved, ResolutionState: basetypes.ResolutionResolved,
		Vias: []string{"test.existing"}, Meta: meta(),
	}
	unresolved := graph_store.CloneEdge(existing)
	unresolved.To = basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: target.Name, Method: target.Name, Language: basetypes.LanguageGo}.InitToNodeID()
	unresolved.ResolutionState = basetypes.ResolutionUnresolved
	unresolved.Origin = basetypes.OriginTextMatched
	unresolved.Vias = []string{"test.promoted"}
	unresolved.Meta = meta()
	return []*basetypes.Node{caller, owner, target}, []*basetypes.Edge{existing, unresolved}
}

// readMutationEdges detaches and orders stored edges for exact lifecycle comparisons.
func readMutationEdges(t testing.TB, store graph_store.ContextReader) []*basetypes.Edge {
	t.Helper()
	edges, err := graph_store.ReadAllEdgesStrict(context.Background(), store)
	require.NoError(t, err)
	for i, edge := range edges {
		edges[i] = graph_store.CloneEdge(edge)
	}
	sortResolverEdges(edges)
	return edges
}

// TestNativeUnresolvedTargetResolvesToMaterializedNode follows an opaque endpoint through the resolver.
func TestNativeUnresolvedTargetResolvesToMaterializedNode(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := builtinAuthorityStore(t, backend).(graph_store.Store)
			nodes, calls := promotedMutationFixture(t)
			for _, node := range nodes {
				node.ID = node.IdentityTarget().NativeNodeID()
			}
			edge := calls[1]
			edge.From = nodes[0].ID
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: nodes[2].Name, Method: nodes[2].Name,
				Language: basetypes.LanguageGo, ScopeID: nodes[0].ScopeID}
			target.ID = target.NativeNodeID()
			edge.To, edge.UnresolvedTarget = target.ID, target.Clone()
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{edge}))
			mustResolveAll(t, New(store))
			resolved := readMutationEdges(t, store)
			require.Len(t, resolved, 1)
			require.Equal(t, nodes[2].ID, resolved[0].To)
			require.Equal(t, basetypes.ResolutionResolved, resolved[0].ResolutionState)
			require.Nil(t, resolved[0].UnresolvedTarget)
		})
	}
}

// TestPromotedCallMutationLifecycle retains independent occurrences and persisted evidence.
func TestPromotedCallMutationLifecycle(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = newTestStore()
			path := filepath.Join(t.TempDir(), "calls.sqlite")
			var db *graph_sqlite.Store
			if backend == "sqlite" {
				var err error
				db, err = graph_sqlite.Open(path)
				require.NoError(t, err)
				store = db
				t.Cleanup(func() { require.NoError(t, db.Close()) })
			}
			nodes, calls := promotedMutationFixture(t)
			peer := graph_store.CloneEdge(calls[0])
			peer.SourceCol = 19
			peer.Meta[basetypes.MetaOccurrenceID] = "execute:12:19"
			peer.Vias = []string{"test.peer"}
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, append(calls, peer)))
			mustResolveAll(t, New(store))
			after := readMutationEdges(t, store)
			require.Len(t, after, 2)
			for _, edge := range after {
				require.Equal(t, nodes[0].ID, edge.From)
				require.Equal(t, nodes[2].ID, edge.To)
				if edge.SourceCol == 7 {
					require.Equal(t, "execute:12:7", edge.Meta[basetypes.MetaOccurrenceID])
					require.Equal(t, []string{"test.existing", "test.promoted"}, edge.Vias)
				} else {
					require.Equal(t, 19, edge.SourceCol)
					require.Equal(t, "execute:12:19", edge.Meta[basetypes.MetaOccurrenceID])
					require.Equal(t, []string{"test.peer"}, edge.Vias)
				}
			}
			require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
			mustResolveAll(t, New(store))
			require.Equal(t, after, readMutationEdges(t, store))
			if db != nil {
				require.NoError(t, db.Close())
				var err error
				db, err = graph_sqlite.Open(path)
				require.NoError(t, err)
				require.Equal(t, after, readMutationEdges(t, db))
				mustResolveAll(t, New(db))
				require.Equal(t, after, readMutationEdges(t, db))
				require.NoError(t, db.VerifyEdgeIdentitiesContext(t.Context()))
			}
		})
	}
}

type promotedMutationProbe struct {
	graph_store.Store
	before func(basetypes.EdgeMutation) error
}

// ApplyEdgeMutationContext exposes the atomic boundary without bypassing backend validation.
func (p *promotedMutationProbe) ApplyEdgeMutationContext(ctx context.Context, mutation basetypes.EdgeMutation) (basetypes.EdgeMutationResult, error) {
	if err := p.before(mutation); err != nil {
		return basetypes.EdgeMutationResult{}, err
	}
	return p.Store.ApplyEdgeMutationContext(ctx, mutation)
}

// TestPromotedCallMutationFailure preserves deletions and survivor evidence on rejected writes.
func TestPromotedCallMutationFailure(t *testing.T) {
	rejected := errors.New("injected promoted call publication failure")
	for _, backend := range []string{"memory", "sqlite"} {
		for _, mode := range []string{"reject", "cancel", "invalid-key"} {
			t.Run(backend+"/"+mode, func(t *testing.T) {
				store := builtinAuthorityStore(t, backend).(graph_store.Store)
				nodes, calls := promotedMutationFixture(t)
				require.NoError(t, store.AddBatchContext(t.Context(), nodes, calls))
				before := readMutationEdges(t, store)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				called := false
				probe := &promotedMutationProbe{Store: store, before: func(mutation basetypes.EdgeMutation) error {
					called = true
					require.Equal(t, before, readMutationEdges(t, store))
					require.Len(t, mutation.RemoveKeys, 1)
					require.Equal(t, basetypes.EdgeKeyOf(calls[1]), mutation.RemoveKeys[0])
					require.Len(t, mutation.UpsertEdges, 1)
					require.Equal(t, []string{"test.existing", "test.promoted"}, mutation.UpsertEdges[0].Vias)
					switch mode {
					case "reject":
						return rejected
					case "cancel":
						cancel()
					case "invalid-key":
						mutation.RemoveKeys[0].Line = 999
					}
					return nil
				}}
				_, err := New(probe).ResolveAllResult(ctx)
				require.True(t, called)
				require.Error(t, err)
				if mode == "reject" {
					require.ErrorIs(t, err, rejected)
				}
				if mode == "cancel" {
					require.ErrorIs(t, err, context.Canceled)
				}
				require.Equal(t, before, readMutationEdges(t, store))
				require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
				mustResolveAll(t, New(store))
				require.Len(t, readMutationEdges(t, store), 1)
			})
		}
	}
}

// TestResolverMutationChronology retains initial keys and publishes independent originals only on success.
func TestResolverMutationChronology(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := builtinAuthorityStore(t, backend).(graph_store.Store)
			nodes, calls := promotedMutationFixture(t)
			independent := graph_store.CloneEdge(calls[1])
			independent.Line = 20
			independent.Meta[basetypes.MetaOccurrenceID] = "independent:20"
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, append(calls, independent)))
			duplicate := graph_store.CloneEdge(calls[1])
			originalKey := basetypes.EdgeKeyOf(duplicate)
			first := graph_store.NewEdgeReindex(duplicate, originalKey)
			duplicate.To = nodes[2].ID
			intermediateKey := basetypes.EdgeKeyOf(duplicate)
			second := graph_store.NewEdgeReindex(duplicate, intermediateKey)
			duplicate.From = nodes[2].ID
			working := graph_store.CloneEdge(independent)
			oldWorking := graph_store.CloneEdge(working)
			replacement := graph_store.CloneEdge(working)
			replacement.To = nodes[2].ID
			update := graph_store.EdgeReindex{Original: working, Edge: replacement}
			key := basetypes.EdgeKeyOf(working)
			update.OldKey = &key
			ctx := &ResolverContext{
				context:          t.Context(),
				pendingReindexes: []graph_store.EdgeReindex{first, update, second},
				discardedEdges:   map[*basetypes.Edge]basetypes.EdgeKey{duplicate: intermediateKey},
				callsBySite:      buildCallsiteIndex([]*basetypes.Edge{duplicate, calls[0]}),
			}
			require.True(t, ctx.isFilteredCall(duplicate))
			require.False(t, queueResolverRetarget(ctx, duplicate, nodes[0].ID))
			query := graph_store.CloneEdge(calls[0])
			require.Equal(t, []*basetypes.Edge{calls[0]}, ctx.callsiteCalls(query))
			before := readMutationEdges(t, store)
			rejected := errors.New("reject chronological mutation")
			probe := &promotedMutationProbe{Store: store, before: func(m basetypes.EdgeMutation) error {
				// Repeated removal requests must collapse to the same original key.
				require.Equal(t, []basetypes.EdgeKey{originalKey}, m.RemoveKeys)
				require.Len(t, m.Replacements, 1)
				require.Equal(t, key, m.Replacements[0].OldKey)
				return rejected
			}}
			require.ErrorIs(t, New(probe).publishResolverMutations(ctx, []basetypes.EdgeKey{originalKey}, nil), rejected)
			require.Equal(t, oldWorking, working)
			require.Equal(t, before, readMutationEdges(t, store))
			require.NoError(t, New(store).publishResolverMutations(ctx, []basetypes.EdgeKey{originalKey}, nil))
			require.Equal(t, replacement, working)
			remaining := readMutationEdges(t, store)
			require.Len(t, remaining, 2)
			for _, edge := range remaining {
				require.Equal(t, nodes[0].ID, edge.From)
				require.Equal(t, nodes[2].ID, edge.To)
			}
			require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
		})
	}
}

// TestResolverRemovalSuppressesLaterWrites prevents superseded edges from being recreated by attributes or replacements.
func TestResolverRemovalSuppressesLaterWrites(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := builtinAuthorityStore(t, backend).(graph_store.Store)
			nodes, calls := promotedMutationFixture(t)
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, calls))
			old := basetypes.EdgeKeyOf(calls[1])
			edge := graph_store.CloneEdge(calls[1])
			edge.To = nodes[2].ID
			ctx := &ResolverContext{context: t.Context(), pendingReindexes: []graph_store.EdgeReindex{graph_store.NewEdgeReindex(edge, old)}}
			attributes := map[*basetypes.Edge]struct{}{graph_store.CloneEdge(calls[1]): {}}
			require.NoError(t, New(store).publishResolverMutations(ctx, []basetypes.EdgeKey{old, old}, attributes))
			remaining := readMutationEdges(t, store)
			require.Equal(t, []*basetypes.Edge{calls[0]}, remaining)
			require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))
		})
	}
}

// BenchmarkResolverDuplicatePublication measures queue processing without backend I/O.
func BenchmarkResolverDuplicatePublication(b *testing.B) {
	for _, size := range []int{1000, 10000} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			nodes, calls := promotedMutationFixture(b)
			ctx := &ResolverContext{context: context.Background(), discardedEdges: make(map[*basetypes.Edge]basetypes.EdgeKey, size)}
			for i := 0; i < size; i++ {
				edge := graph_store.CloneEdge(calls[1])
				edge.SourceCol = i + 1
				key := basetypes.EdgeKeyOf(edge)
				edge.To = nodes[2].ID
				ctx.pendingReindexes = append(ctx.pendingReindexes, graph_store.NewEdgeReindex(edge, key))
				ctx.discardedEdges[edge] = key
			}
			stop := errors.New("stop before backend I/O")
			resolver := New(&promotedMutationProbe{before: func(basetypes.EdgeMutation) error { return stop }})
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := resolver.publishResolverMutations(ctx, nil, nil); !errors.Is(err, stop) {
					b.Fatal(err)
				}
			}
		})
	}
}
