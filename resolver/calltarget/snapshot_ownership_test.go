package calltarget

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// resolverPublicationProbe observes the first replacement before it can affect the source graph.
type resolverPublicationProbe struct {
	*graph_memory.Graph
	before func([]graph_store.EdgeReindex) error
}

// ReindexEdgesContext observes the resolver's prepared replacement before applying it.
func (probe *resolverPublicationProbe) ReindexEdgesContext(ctx context.Context, batch []graph_store.EdgeReindex) error {
	if err := probe.before(batch); err != nil {
		return err
	}
	return probe.Graph.ReindexEdgesContext(ctx, batch)
}

// TestResolverSnapshotOwnershipAtReindex verifies the mutation boundary and the pinned reader.
func TestResolverSnapshotOwnershipAtReindex(t *testing.T) {
	const (
		callerID      = "caller"
		targetID      = "selected"
		metaKey       = "test_nested"
		metaField     = "values"
		originalValue = "original"
	)
	rejected := errors.New("injected reindex rejection")
	for _, tc := range []struct {
		name   string
		reject bool
	}{
		{name: "publish"},
		{name: "reject-before-write", reject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			g := newTestStore()
			edge := makeEdge(callerID, unresolvedTestID("Do"), basetypes.EdgeCalls)
			edge.Meta = map[string]any{metaKey: map[string]any{metaField: []string{originalValue}}}
			require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{
				makeNode(callerID, basetypes.KindFunction, "Handler", "pkg/x.go", "pkg"),
				makeNode(targetID, basetypes.KindFunction, "Do", "pkg/do.go", "pkg"),
				makeNode("other", basetypes.KindFunction, "Do", "other/do.go", "other"),
			}, []*basetypes.Edge{edge}))
			current := func() *basetypes.Edge {
				got, err := g.GetOutEdgesContext(ctx, callerID)
				require.NoError(t, err)
				require.Len(t, got, 1)
				return got[0]
			}
			original := graph_store.CloneEdge(current())
			identity, err := g.SnapshotIdentityContext(ctx)
			require.NoError(t, err)
			called := false
			probe := &resolverPublicationProbe{Graph: g, before: func(batch []graph_store.EdgeReindex) error {
				require.False(t, called)
				called = true
				require.Len(t, batch, 1)
				require.Equal(t, basetypes.EdgeKeyOf(original), *batch[0].OldKey)
				require.Equal(t, targetID, batch[0].Edge.To)
				require.Equal(t, original, current())
				nested, ok := batch[0].Edge.Meta[metaKey].(map[string]any)
				require.True(t, ok)
				require.Equal(t, []string{originalValue}, nested[metaField])
				if tc.reject {
					nested[metaField].([]string)[0] = "replacement only"
					require.Equal(t, original, current())
					return rejected
				}
				return nil
			}}
			require.NoError(t, g.WithContextReadSession(ctx, func(pinned graph_store.ContextReader) error {
				_, err := New(probe).ResolveAllResult(ctx)
				if tc.reject {
					require.ErrorIs(t, err, rejected)
					require.Equal(t, original, current())
				} else {
					require.NoError(t, err)
					require.Equal(t, targetID, current().To)
					require.Equal(t, original.Meta[metaKey], current().Meta[metaKey])
				}
				seen, err := graph_store.ReadOutEdgesStrict(ctx, pinned, callerID)
				require.NoError(t, err)
				require.Equal(t, []*basetypes.Edge{original}, seen)
				return nil
			}))
			require.True(t, called)
			after, err := g.SnapshotIdentityContext(ctx)
			require.NoError(t, err)
			if tc.reject {
				require.Equal(t, identity, after)
			} else {
				require.NotEqual(t, identity, after)
			}
		})
	}
}

// TestLateCandidateRetargetKeepsBorrowedEdge verifies the late reindex boundary.
func TestLateCandidateRetargetKeepsBorrowedEdge(t *testing.T) {
	rejected := errors.New("injected late write rejection")
	for _, tc := range []struct {
		name   string
		reject bool
		cancel bool
	}{
		{name: "publish"},
		{name: "reject-before-write", reject: true},
		{name: "cancel-at-write", cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)
			g := newTestStore()
			target := basetypes.ToNode{
				NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write",
				TypeName: "PipeWriter", Language: basetypes.LanguageGo, IsResolved: true,
			}.ToNodeID()
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", Language: basetypes.LanguageGo}
			candidate := &basetypes.Node{
				ID: target, Kind: basetypes.KindMethod, Name: "Write", TypeName: "PipeWriter",
				Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaCandidate: true},
			}
			edge := &basetypes.Edge{
				From: caller.ID, To: candidate.ID, Kind: basetypes.EdgeCalls,
				ResolutionState: basetypes.ResolutionResolved, Origin: basetypes.OriginASTResolved,
			}
			require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{caller, candidate}, []*basetypes.Edge{edge}))
			first, err := g.GetOutEdgesContext(t.Context(), caller.ID)
			require.NoError(t, err)
			require.Len(t, first, 1)
			borrowed := first[0]
			old := graph_store.CloneEdge(borrowed)
			identity, err := g.SnapshotIdentityContext(t.Context())
			require.NoError(t, err)
			called := false
			var replacement *basetypes.Edge
			probe := &resolverPublicationProbe{Graph: g, before: func(batch []graph_store.EdgeReindex) error {
				require.False(t, called)
				called = true
				require.Len(t, batch, 1)
				require.Equal(t, basetypes.EdgeKeyOf(old), *batch[0].OldKey)
				require.Equal(t, old, borrowed)
				replacement = graph_store.CloneEdge(batch[0].Edge)
				require.False(t, basetypes.IsResolvedTarget(replacement.To))
				require.Equal(t, basetypes.ResolutionUnresolved, replacement.ResolutionState)
				require.NotNil(t, replacement.Meta[basetypes.MetaCandidateEvidence])
				if tc.reject {
					return rejected
				}
				if tc.cancel {
					cancel()
				}
				return nil
			}}
			_, err = New(probe).ResolveAllResult(ctx)
			require.True(t, called)
			afterIdentity, readErr := g.SnapshotIdentityContext(t.Context())
			require.NoError(t, readErr)
			if tc.reject || tc.cancel {
				require.Equal(t, old, borrowed)
				require.Equal(t, identity, afterIdentity)
			} else {
				require.NotEqual(t, identity, afterIdentity)
			}
			after, readErr := g.GetOutEdgesContext(t.Context(), caller.ID)
			require.NoError(t, readErr)
			switch {
			case tc.reject:
				require.ErrorIs(t, err, rejected)
				require.Equal(t, []*basetypes.Edge{old}, after)
			case tc.cancel:
				require.ErrorIs(t, err, context.Canceled)
				require.Equal(t, []*basetypes.Edge{old}, after)
			default:
				require.NoError(t, err)
				require.Equal(t, []*basetypes.Edge{replacement}, after)
			}
		})
	}
}

// lateParserMarkerWriter introduces a marked edge after the detached fact pass.
type lateParserMarkerWriter struct {
	*graph_memory.Graph
	before  func([]*basetypes.Edge) error
	persist func(context.Context, *basetypes.Edge) error
}

func (p *lateParserMarkerWriter) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	edges, err := p.Graph.AllEdgesContext(ctx)
	if err != nil {
		return nil, err
	}
	if err = p.before(edges); err != nil {
		return nil, err
	}
	return edges, nil
}
func (p *lateParserMarkerWriter) PersistEdgeAttributesContext(ctx context.Context, e *basetypes.Edge) error {
	return p.persist(ctx, e)
}

// TestLateParserMarkerCleanupPublication guards the last live attribute write.
func TestLateParserMarkerCleanupPublication(t *testing.T) {
	reject := errors.New("injected late attribute rejection")
	for _, mode := range []string{"success", "reject", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			g := newTestStore()
			caller := makeNode("caller", basetypes.KindFunction, "Caller", "pkg/caller.go", "pkg")
			target := makeNode("target", basetypes.KindFunction, "Target", "pkg/target.go", "pkg")
			edge := makeEdge(caller.ID, target.ID, basetypes.EdgeReferences)
			edge.Origin = basetypes.OriginASTResolved
			edge.Meta = map[string]any{"nested": map[string]any{"values": []string{"kept"}}}
			require.NoError(t, g.AddBatchContext(ctx, []*basetypes.Node{caller, target}, []*basetypes.Edge{edge}))
			current := func() *basetypes.Edge {
				got, err := g.GetOutEdgesContext(t.Context(), caller.ID)
				require.NoError(t, err)
				require.Len(t, got, 1)
				return got[0]
			}
			var old *basetypes.Edge
			var lastReadSlice, borrowedSlice []*basetypes.Edge
			var borrowedElement *basetypes.Edge
			var sameIdentity func() bool
			published := false
			reads := 0
			probe := &lateParserMarkerWriter{Graph: g, before: func(edges []*basetypes.Edge) error {
				reads++
				if old != nil {
					lastReadSlice = edges
					return nil
				}
				require.Len(t, edges, 1)
				marked := graph_store.CloneEdge(edges[0])
				marked.Meta[basetypes.MetaResolverReason] = basetypes.ResolverReasonCrossFileOrDynamic
				require.NoError(t, g.PersistEdgeAttributesContext(t.Context(), marked))
				old = graph_store.CloneEdge(current())
				id, err := g.SnapshotIdentityContext(t.Context())
				require.NoError(t, err)
				sameIdentity = func() bool {
					now, err := g.SnapshotIdentityContext(t.Context())
					require.NoError(t, err)
					return now == id
				}
				return nil
			}, persist: func(ctx context.Context, replacement *basetypes.Edge) error {
				require.NotNil(t, old)
				require.GreaterOrEqual(t, reads, 2, "late write must follow provenance and live reread")
				require.False(t, published)
				published = true
				borrowedSlice = lastReadSlice
				require.Len(t, borrowedSlice, 1)
				borrowedElement = borrowedSlice[0]
				require.Equal(t, basetypes.EdgeKeyOf(old), basetypes.EdgeKeyOf(replacement))
				require.NotContains(t, replacement.Meta, basetypes.MetaResolverReason)
				require.Equal(t, old, current(), "published edge changed before persistence")
				switch mode {
				case "reject":
					replacement.Meta["nested"].(map[string]any)["values"].([]string)[0] = "replacement only"
					require.Equal(t, old, current())
					return reject
				case "cancel":
					cancel()
				}
				return g.PersistEdgeAttributesContext(ctx, replacement)
			}}
			_, err := New(probe).ResolveAllResult(ctx)
			require.True(t, published)
			require.NotNil(t, borrowedElement)
			require.Same(t, borrowedElement, borrowedSlice[0], "late cleanup must not replace a cached slice element")
			switch mode {
			case "reject":
				require.ErrorIs(t, err, reject)
			case "cancel":
				require.ErrorIs(t, err, context.Canceled)
			default:
				require.NoError(t, err)
				require.NotContains(t, current().Meta, basetypes.MetaResolverReason)
				require.Equal(t, old.Meta["nested"], current().Meta["nested"])
				return
			}
			require.Equal(t, old, current())
			require.True(t, sameIdentity())
		})
	}
}
