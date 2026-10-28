package storetest_test

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// rewriteStore composes the capabilities exercised by atomic replacement conformance tests.
type rewriteStore interface {
	graph_store.ContextGraphWriter
	graph_store.ContextGraphRewriter
	graph_store.ContextConstantValueWriter
	graph_store.ContextConstantValueReader
}

// rewriteCancelContext cancels at a deterministic cancellation checkpoint, including commit checks.
type rewriteCancelContext struct {
	context.Context
	cancel context.CancelFunc
	checks atomic.Int64
	at     int64
}

// Err injects cancellation without changing the underlying context contract.
func (c *rewriteCancelContext) Err() error {
	if c.checks.Add(1) == c.at {
		c.cancel()
	}
	return c.Context.Err()
}

// TestGraphRewriteCancellationCheckpoints proves errors never expose partly committed rewrites.
func TestGraphRewriteCancellationCheckpoints(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			for checkpoint := int64(1); checkpoint <= 64; checkpoint++ {
				t.Run(fmt.Sprint(checkpoint), func(t *testing.T) {
					g := newRewriteStore(t, backend)
					n := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "before"}
					require.NoError(t, g.AddNodeContext(t.Context(), n))
					rev, err := g.ProjectionRevisionContext(t.Context())
					require.NoError(t, err)
					copy := *n
					copy.Name = "after"
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					injected := &rewriteCancelContext{Context: ctx, cancel: cancel, at: checkpoint}
					err = g.ApplyGraphRewriteContext(injected, graph_store.GraphRewrite{ExpectedRevision: rev, Nodes: []*basetypes.Node{&copy}})
					got, readErr := g.GetNodeContext(t.Context(), "a")
					require.NoError(t, readErr)
					after, readErr := g.ProjectionRevisionContext(t.Context())
					require.NoError(t, readErr)
					if err != nil {
						require.Equal(t, "before", got.Name)
						require.Equal(t, rev, after)
					} else {
						require.Equal(t, "after", got.Name)
						require.Greater(t, after, rev)
					}
				})
			}
		})
	}
}

// newRewriteStore creates an isolated backend with deterministic lifecycle cleanup.
func newRewriteStore(t *testing.T, backend string) rewriteStore {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	s, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

// TestAtomicGraphRewrite verifies failed staging, cancellation, version conflicts and complete publication.
func TestAtomicGraphRewrite(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			g := newRewriteStore(t, backend)
			a := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "before"}
			b := &basetypes.Node{ID: "b", Kind: basetypes.KindFunction, Name: "obsolete"}
			e := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls}
			require.NoError(t, g.AddBatchContext(t.Context(), []*basetypes.Node{a, b}, []*basetypes.Edge{e}))
			revision, err := g.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			node := *a
			node.Name = "after"
			rewrite := graph_store.GraphRewrite{ExpectedRevision: revision, Nodes: []*basetypes.Node{&node}, RemoveNodeIDs: []string{"b"}, Edges: basetypes.EdgeMutation{Replacements: []basetypes.EdgeReplacement{{OldKey: basetypes.EdgeKey{From: "missing", To: "b", Kind: basetypes.EdgeCalls}, New: &basetypes.Edge{From: "a", To: "a", Kind: basetypes.EdgeCalls}}}}}
			require.Error(t, g.ApplyGraphRewriteContext(t.Context(), rewrite))
			got, err := g.GetNodeContext(t.Context(), "a")
			require.NoError(t, err)
			require.Equal(t, "before", got.Name)
			after, err := g.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			require.Equal(t, revision, after)
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			require.ErrorIs(t, g.ApplyGraphRewriteContext(ctx, rewrite), context.Canceled)
			rewrite.ExpectedRevision++
			require.ErrorIs(t, g.ApplyGraphRewriteContext(t.Context(), rewrite), graph_store.ErrGraphRevisionConflict)
			rewrite.ExpectedRevision = revision
			rewrite.Edges.Replacements[0].OldKey = basetypes.EdgeKeyOf(e)
			require.NoError(t, g.ApplyGraphRewriteContext(t.Context(), rewrite))
			got, err = g.GetNodeContext(t.Context(), "a")
			require.NoError(t, err)
			require.Equal(t, "after", got.Name)
			got, err = g.GetNodeContext(t.Context(), "b")
			require.NoError(t, err)
			require.Nil(t, got)
			edges, err := g.AllEdgesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, edges, 1)
			require.Equal(t, "a", edges[0].To)
		})
	}
}

// TestAtomicConstantReplacement verifies validation, stable deduplication and clearing stale facts.
func TestAtomicConstantReplacement(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			g := newRewriteStore(t, backend)
			scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
			require.NoError(t, err)
			n := &basetypes.Node{Kind: basetypes.KindConstant, Name: "Value", FilePath: "main.go", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "."}
			n.InitNodeID()
			require.NoError(t, g.AddNodeContext(t.Context(), n))
			row := graph_store.ConstantValueRow{NodeID: n.ID, FilePath: "./main.go", Value: "old"}
			require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), scopeID, "main.go", []graph_store.ConstantValueRow{row, row}))
			for _, tc := range []struct {
				name string
				rows []graph_store.ConstantValueRow
			}{
				{"conflicting duplicate", []graph_store.ConstantValueRow{row, {NodeID: n.ID, FilePath: "main.go", Value: "other"}}},
				{"missing node", []graph_store.ConstantValueRow{{NodeID: "missing", FilePath: "main.go"}}},
				{"wrong file", []graph_store.ConstantValueRow{{NodeID: n.ID, FilePath: "other.go"}}},
				{"wrong scope", []graph_store.ConstantValueRow{{NodeID: n.ID, FilePath: "main.go", ScopeID: "other"}}},
			} {
				t.Run(tc.name, func(t *testing.T) {
					require.Error(t, g.ReplaceConstantValuesContext(t.Context(), scopeID, "main.go", tc.rows))
				})
			}
			got, err := g.ConstantValuesByNodeIDsContext(t.Context(), scopeID, []string{n.ID})
			require.NoError(t, err)
			require.Equal(t, map[string]string{n.ID: "old"}, got)
			row.Value = "new"
			require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), scopeID, "main.go", []graph_store.ConstantValueRow{row}))
			require.NoError(t, g.ReplaceConstantValuesContext(t.Context(), scopeID, "main.go", nil))
			got, err = g.ConstantValuesByNodeIDsContext(t.Context(), scopeID, []string{n.ID})
			require.NoError(t, err)
			require.Equal(t, map[string]string{}, got)
		})
	}
}

// TestRewriteReadSessionKeepsBeforeState verifies a session cannot observe a half-published rewrite.
func TestRewriteReadSessionKeepsBeforeState(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			g := newRewriteStore(t, backend)
			n := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "before"}
			require.NoError(t, g.AddNodeContext(t.Context(), n))
			revision, err := g.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			provider := g.(graph_store.ContextReadSessionProvider)
			require.NoError(t, provider.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
				copy := *n
				copy.Name = "after"
				if err := g.ApplyGraphRewriteContext(t.Context(), graph_store.GraphRewrite{ExpectedRevision: revision, Nodes: []*basetypes.Node{&copy}}); err != nil {
					return err
				}
				got, err := reader.GetNodeContext(t.Context(), "a")
				require.NoError(t, err)
				require.Equal(t, "before", got.Name)
				seen, err := reader.ProjectionRevisionContext(t.Context())
				require.NoError(t, err)
				require.Equal(t, revision, seen)
				return nil
			}))
			got, err := g.GetNodeContext(t.Context(), "a")
			require.NoError(t, err)
			require.Equal(t, "after", got.Name)
		})
	}
}

// TestDetachedEdgeUpdatesPersist verifies snapshot readers never need pointer aliases to update evidence.
func TestDetachedEdgeUpdatesPersist(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			g := newRewriteStore(t, backend)
			e := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred}
			require.NoError(t, g.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}}, []*basetypes.Edge{e}))
			copy := graph_store.CloneEdge(e)
			changed, err := g.SetEdgeProvenanceContext(t.Context(), copy, basetypes.OriginASTResolved)
			require.NoError(t, err)
			require.True(t, changed)
			copy.Meta = map[string]any{basetypes.MetaDoc: "detached evidence"}
			require.NoError(t, g.PersistEdgeAttributesContext(t.Context(), copy))
			got, err := g.GetOutEdgesContext(t.Context(), "a")
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, basetypes.OriginASTResolved, got[0].Origin)
			require.Equal(t, "detached evidence", got[0].Meta[basetypes.MetaDoc])
		})
	}
}
