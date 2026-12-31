package calltarget

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestConstructorReplacementDefersPublication preserves old keys until the resolver batch commits.
func TestConstructorReplacementDefersPublication(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := builtinAuthorityStore(t, backend).(graph_store.Store)
			nodes, calls := promotedMutationFixture(t)
			owner := nodes[1]
			call := graph_store.CloneEdge(calls[1])
			call.To = basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: owner.Name, TypeName: owner.Name, Method: owner.Name, Language: basetypes.LanguageGo, ScopeID: owner.ScopeID}.InitToNodeID()
			call.Meta[basetypes.MetaIsConstructor] = true
			require.NoError(t, store.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{call}))
			before := readMutationEdges(t, store)
			working := graph_store.CloneEdge(call)
			ctx := &ResolverContext{context: t.Context(), nodeByID: map[string]*basetypes.Node{owner.ID: owner}, nodesByName: map[string][]*basetypes.Node{owner.Name: {owner}}}
			require.True(t, New(store).replaceConstructorCallWithInstantiation(ctx, working, owner.Name))
			require.Equal(t, before, readMutationEdges(t, store), "preparing a constructor must not consume its persisted call before later passes")
			require.Len(t, ctx.pendingReindexes, 1)
			require.Equal(t, basetypes.EdgeKeyOf(call), *ctx.pendingReindexes[0].OldKey)
			require.Equal(t, basetypes.EdgeInstantiates, working.Kind)
			require.Equal(t, owner.ID, working.To)
			require.Equal(t, call.Meta[basetypes.MetaOccurrenceID], working.Meta[basetypes.MetaOccurrenceID])
			require.NoError(t, New(store).publishResolverMutations(ctx, nil, nil))
			after := readMutationEdges(t, store)
			require.Equal(t, []*basetypes.Edge{working}, after)
			require.NoError(t, store.VerifyEdgeIdentitiesContext(t.Context()))

			duplicate := graph_store.CloneEdge(call)
			duplicate.SourceCol = 19
			require.NoError(t, store.AddEdgeContext(t.Context(), duplicate))
			ctx.pendingReindexes = nil
			ctx.discardedEdges = nil
			duplicateBefore := readMutationEdges(t, store)
			require.True(t, New(store).discardResolverEdge(ctx, duplicate))
			require.Equal(t, duplicateBefore, readMutationEdges(t, store))
			rejected := errors.New("reject constructor cleanup")
			probe := &promotedMutationProbe{Store: store, before: func(basetypes.EdgeMutation) error { return rejected }}
			require.ErrorIs(t, New(probe).publishResolverMutations(ctx, nil, nil), rejected)
			require.Equal(t, duplicateBefore, readMutationEdges(t, store))
			require.NoError(t, New(store).publishResolverMutations(ctx, nil, nil))
			require.Equal(t, after, readMutationEdges(t, store))
		})
	}
}
