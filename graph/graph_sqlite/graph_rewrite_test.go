package graph_sqlite

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestGraphRewriteRollsBackEverySQLStage injects backend failures after earlier writes have succeeded.
func TestGraphRewriteRollsBackEverySQLStage(t *testing.T) {
	for _, stage := range []struct{ name, table, event string }{
		{"nodes", "nodes", "INSERT"}, {"edges", "edges", "INSERT"}, {"delete", "nodes", "DELETE"},
	} {
		t.Run(stage.name, func(t *testing.T) {
			s, err := Open(":memory:")
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, s.Close()) })
			a := &basetypes.Node{ID: "a", Kind: basetypes.KindFunction, Name: "before"}
			b := &basetypes.Node{ID: "b", Kind: basetypes.KindFunction, Name: "obsolete"}
			e := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls}
			require.NoError(t, s.AddBatchContext(t.Context(), []*basetypes.Node{a, b}, []*basetypes.Edge{e}))
			revision, err := s.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			_, err = s.db.Exec(fmt.Sprintf(`CREATE TRIGGER injected_failure BEFORE %s ON %s BEGIN SELECT RAISE(ABORT,'injected rewrite failure'); END`, stage.event, stage.table))
			require.NoError(t, err)
			copy := *a
			copy.Name = "after"
			err = s.ApplyGraphRewriteContext(t.Context(), graph_store.GraphRewrite{ExpectedRevision: revision, Nodes: []*basetypes.Node{&copy}, Edges: basetypes.EdgeMutation{Replacements: []basetypes.EdgeReplacement{{OldKey: basetypes.EdgeKeyOf(e), New: &basetypes.Edge{From: "a", To: "a", Kind: basetypes.EdgeCalls}}}}, RemoveNodeIDs: []string{"b"}})
			require.ErrorContains(t, err, "injected rewrite failure")
			got, err := s.GetNodeContext(t.Context(), "a")
			require.NoError(t, err)
			require.Equal(t, "before", got.Name)
			got, err = s.GetNodeContext(t.Context(), "b")
			require.NoError(t, err)
			require.Equal(t, "obsolete", got.Name)
			edges, err := s.AllEdgesContext(t.Context())
			require.NoError(t, err)
			require.Len(t, edges, 1)
			require.Equal(t, "b", edges[0].To)
			after, err := s.ProjectionRevisionContext(t.Context())
			require.NoError(t, err)
			require.Equal(t, revision, after)
		})
	}
}
