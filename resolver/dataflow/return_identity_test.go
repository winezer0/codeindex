package dataflow

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestReturnIdentitySurvivesMaterialization preserves repeated-call and return-slot facts across backends.
func TestReturnIdentitySurvivesMaterialization(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "identities.sqlite"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			want := map[string]*basetypes.Edge{}
			for _, item := range []struct {
				owner, site string
				col         int
			}{{"first", "outer", 5}, {"first", "nested", 20}, {"second", "outer", 5}} {
				meta := map[string]any{basetypes.MetaCallerCallable: item.owner,
					basetypes.MetaCalleeTarget: "read", basetypes.MetaCallSiteID: item.site,
					basetypes.MetaOccurrenceID:  item.owner + ":" + item.site,
					basetypes.MetaReturnsToCall: true, basetypes.MetaCandidate: true}
				call := &basetypes.Edge{From: item.owner, To: "read", Kind: basetypes.EdgeCalls,
					SourceFile: "flow.go", Line: 7, SourceCol: item.col, Meta: graphcopy.CloneMeta(meta)}
				require.NoError(t, store.AddEdgeContext(t.Context(), call))
				for slot := range 2 {
					binding := graphcopy.CloneEdge(call)
					binding.Kind = basetypes.EdgeReturnsTo
					binding.To = fmt.Sprintf("%s:%s:%d", item.owner, item.site, slot)
					binding.Meta[basetypes.MetaReturnPosition] = slot
					require.NoError(t, store.AddEdgeContext(t.Context(), binding))
					expected := graphcopy.CloneEdge(binding)
					expected.From = "read"
					want[binding.To] = expected
				}
			}
			for range 2 {
				require.NoError(t, MaterializeParams(t.Context(), store))
			}
			for id, expected := range want {
				rows := graph_testutil.InEdges(t, t.Context(), store, id)
				require.Equal(t, []*basetypes.Edge{expected}, rows)
			}
		})
	}
}

// TestReturnIdentityUsesOriginalCaller repairs a previously resolved wrong overload and remains idempotent.
func TestReturnIdentityUsesOriginalCaller(t *testing.T) {
	g := graph_memory.New()
	meta := map[string]any{basetypes.MetaReturnsToCall: true, basetypes.MetaCallerCallable: "caller", basetypes.MetaCalleeTarget: "pick"}
	require.NoError(t, g.AddBatchContext(t.Context(), nil, []*basetypes.Edge{
		{From: "caller", To: "right-overload", Kind: basetypes.EdgeCalls, SourceFile: "Caller.java", Line: 7, SourceCol: 30},
		{From: "wrong-overload", To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "Caller.java", Line: 7, SourceCol: 30, Meta: meta},
	}))
	for range 2 {
		require.NoError(t, MaterializeParams(t.Context(), g))
		edges := graph_testutil.InEdges(t, t.Context(), g, "result")
		require.Len(t, edges, 1)
		require.Equal(t, "right-overload", edges[0].From)
	}
}

// TestNestedReturnIdentityDoesNotBindToASiblingCall keeps same-column nested
// calls separate when only the inner call has a resolved target.
func TestNestedReturnIdentityDoesNotBindToASiblingCall(t *testing.T) {
	for _, outerResolved := range []bool{false, true} {
		t.Run(map[bool]string{false: "outer unresolved", true: "outer resolved"}[outerResolved], func(t *testing.T) {
			graph := graph_memory.New()
			inner := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "R", IsResolved: true}.ToNodeID()
			outerIdentity := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Get", IsResolved: outerResolved}
			outer := outerIdentity.ToNodeID()
			makeCall := func(target, site, occurrence string) *basetypes.Edge {
				return &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeCalls, SourceFile: "nested.go", Line: 9, SourceCol: 17,
					Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: site, basetypes.MetaOccurrenceID: occurrence}}
			}
			innerCall, outerCall := makeCall(inner, "inner", "inner-occurrence"), makeCall(outer, "outer", "outer-occurrence")
			outerCall.SetTarget(outerIdentity)
			meta := map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCalleeTarget: outer,
				basetypes.MetaCallSiteID: "outer", basetypes.MetaOccurrenceID: "outer-occurrence", basetypes.MetaReturnsToCall: true}
			result := &basetypes.Edge{From: "owner", To: "output", Kind: basetypes.EdgeReturnsTo, SourceFile: "nested.go", Line: 9, SourceCol: 17, Meta: meta}
			require.NoError(t, graph.AddBatchContext(t.Context(), nil, []*basetypes.Edge{innerCall, outerCall}))

			got, err := findCallTarget(t.Context(), graph, "owner", result, outer)
			require.NoError(t, err)
			if outerResolved {
				require.Equal(t, outer, got)
			} else {
				require.Empty(t, got, "the resolved inner call cannot claim the unresolved outer return")
			}
		})
	}
}

// TestLegacyReturnCandidatesRejectConflicts keeps unknown-column fallback conservative.
func TestLegacyReturnCandidatesRejectConflicts(t *testing.T) {
	first := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindMethod, TypeName: "A", IsResolved: true}).InitToNodeID()
	second := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindMethod, TypeName: "B", IsResolved: true}).InitToNodeID()
	other := (basetypes.ToNode{Name: "close", NodeKind: basetypes.KindMethod, IsResolved: true}).InitToNodeID()
	text := (basetypes.ToNode{Name: "open", NodeKind: basetypes.KindFunction}).InitToNodeID()
	for _, test := range []struct {
		name    string
		targets []string
		want    string
	}{
		{"same identity", []string{first, first}, first},
		{"different overloads", []string{first, second}, ""},
		{"different names", []string{first, other}, first},
		{"no matching name", []string{other, other}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			// Exercise candidate matching without graph deduplication.
			calls := make([]*basetypes.Edge, 0, len(test.targets))
			for _, target := range test.targets {
				calls = append(calls, &basetypes.Edge{To: target})
			}
			require.Equal(t, test.want, uniqueCallTarget(calls, text))
		})
	}
}
