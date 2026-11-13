package traverse

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestCallConsistencyBackends covers actual calls, conflicts and unknown evidence without strict missing-ID matching.
func TestCallConsistencyBackends(t *testing.T) {
	owner := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "owner", IsResolved: true}.ToNodeID()
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", IsResolved: true}.ToNodeID()
	other := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "other", IsResolved: true}.ToNodeID()
	local := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value", IsResolved: true}.ToNodeID()
	for _, backend := range []string{"memory", "sqlite", "overlay"} {
		for _, name := range []string{"match", "conflict", "position conflict", "candidate call", "candidate alternative", "missing call", "missing occurrence", "missing site", "missing caller", "missing position", "budget", "async", "callback", "event", "shared state"} {
			t.Run(backend+"/"+name, func(t *testing.T) {
				var store graph_store.Store = graph_memory.New()
				if backend == "sqlite" {
					db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "calls.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, db.Close()) })
					store = db
				}
				call := &basetypes.Edge{From: owner, To: target, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 4, SourceCol: 8,
					Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}
				binding := graphcopy.CloneEdge(call)
				binding.From, binding.To, binding.Kind = target, local, basetypes.EdgeReturnsTo
				binding.Meta[basetypes.MetaCallerCallable] = owner
				binding.Meta[basetypes.MetaCalleeTarget] = target
				binding.Meta[basetypes.MetaReturnPosition] = 0
				binding.Meta[basetypes.MetaValueProof] = basetypes.ValueProofVerified
				if name == "conflict" {
					call.To = other
				}
				if name == "position conflict" {
					call.SourceCol++
				}
				if name == "candidate call" {
					call.Meta[basetypes.MetaCandidate] = true
				}
				if name == "candidate alternative" {
					call.To = other
					call.Meta[basetypes.MetaCandidate] = true
				}
				if name == "missing occurrence" {
					delete(call.Meta, basetypes.MetaOccurrenceID)
				}
				if name == "async" {
					binding.Meta[basetypes.MetaMode] = basetypes.MetaModeGoroutine
				}
				if name == "missing site" {
					delete(binding.Meta, basetypes.MetaCallSiteID)
				}
				if name == "missing caller" {
					delete(binding.Meta, basetypes.MetaCallerCallable)
				}
				if name == "missing position" {
					binding.SourceFile, binding.Line, binding.SourceCol = "", 0, 0
				}
				if name == "callback" {
					binding.Meta[basetypes.MetaAsyncCallbackInvocation] = true
				}
				if name == "event" {
					binding.Kind = basetypes.EdgeEmits
				}
				if name == "shared state" {
					binding.Kind = basetypes.EdgeReads
				}
				view := newContextGraphView(store)
				if name != "missing call" && name != "async" && name != "callback" && name != "event" && name != "shared state" {
					if backend == "overlay" {
						var err error
						view, err = NewGraphViewWithFacts(store, EnrichedFactSet{Edges: []*basetypes.Edge{call}})
						require.NoError(t, err)
					} else {
						require.NoError(t, store.AddEdgeContext(t.Context(), call))
					}
				}
				checker := newCallConsistency(view, Policy{Budget: Budget{MaxEdges: 100, MaxStates: 10}})
				if name == "budget" {
					checker.remaining = 0
				}
				for range 2 {
					edges, gaps, err := checker.filter(t.Context(), []*basetypes.Edge{binding})
					require.NoError(t, err)
					if name == "conflict" || name == "position conflict" {
						require.Empty(t, edges)
						require.Empty(t, gaps)
						continue
					}
					require.Len(t, edges, 1)
					if name == "missing call" || name == "missing site" || name == "budget" || name == "candidate call" || name == "candidate alternative" {
						require.True(t, basetypes.IsCandidateValueEdge(edges[0]))
						require.Len(t, gaps, 1)
					} else {
						require.Equal(t, binding, edges[0])
						require.Empty(t, gaps)
					}
				}
				require.Equal(t, basetypes.ValueProofVerified, binding.Meta[basetypes.MetaValueProof], "query must not mutate persisted facts")
			})
		}
	}
}

// TestCallConsistencyCachesOnlyWithinQuery keeps budget loss and cache lifetime explicit.
func TestCallConsistencyCachesOnlyWithinQuery(t *testing.T) {
	reader := &countingQueryReader{Graph: graph_memory.New()}
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", IsResolved: true}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallSiteID: "site"}}
	require.NoError(t, reader.AddEdgeContext(t.Context(), call))
	binding := &basetypes.Edge{From: target, To: "value", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaCallerCallable: "owner"}}
	policy := Policy{Budget: Budget{MaxEdges: 10, MaxStates: 10}}
	view := newContextGraphView(reader)
	checker := newCallConsistency(view, policy)
	for range 128 {
		edges, gaps, err := checker.filter(t.Context(), []*basetypes.Edge{binding})
		require.NoError(t, err)
		require.Len(t, edges, 1)
		require.Empty(t, gaps)
	}
	require.Equal(t, 1, reader.outBatch)
	t.Logf("bindings=128 actual_call_reads=%d query_cache_reuses=127", reader.outBatch)
	_, _, err := newCallConsistency(view, policy).filter(t.Context(), []*basetypes.Edge{binding})
	require.NoError(t, err)
	require.Equal(t, 2, reader.outBatch, "another query must not reuse prior evidence")
	limited := newCallConsistency(view, policy)
	limited.calls["owner"] = []*basetypes.Edge{{From: "owner", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "other", IsResolved: true}.ToNodeID(), Kind: basetypes.EdgeCalls, Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaOccurrenceID: "occ"}}}
	limited.limited["owner"] = true
	binding.Meta[basetypes.MetaOccurrenceID] = "occ"
	for range 2 {
		edges, gaps, err := limited.filter(t.Context(), []*basetypes.Edge{binding})
		require.NoError(t, err)
		require.Len(t, edges, 1)
		require.Len(t, gaps, 1)
		require.Equal(t, basetypes.GapValueContextBudget, gaps[0].Code)
		require.True(t, basetypes.IsCandidateValueEdge(edges[0]))
	}
}

// BenchmarkCallConsistencyQueryCache measures repeated bindings against one actual-call evidence read.
func BenchmarkCallConsistencyQueryCache(b *testing.B) {
	reader := &countingQueryReader{Graph: graph_memory.New()}
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", IsResolved: true}.ToNodeID()
	call := &basetypes.Edge{From: "owner", To: target, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site"}}
	if err := reader.AddEdgeContext(b.Context(), call); err != nil {
		b.Fatal(err)
	}
	binding := &basetypes.Edge{From: target, To: "value", Kind: basetypes.EdgeReturnsTo,
		Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaCallerCallable: "owner"}}
	checker := newCallConsistency(newContextGraphView(reader), Policy{Budget: Budget{MaxEdges: 10, MaxStates: 10}})
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		edges, gaps, err := checker.filter(b.Context(), []*basetypes.Edge{binding})
		if err != nil || len(edges) != 1 || len(gaps) != 0 {
			b.Fatalf("unexpected binding result: edges=%d gaps=%d error=%v", len(edges), len(gaps), err)
		}
	}
	b.StopTimer()
	if reader.outBatch != 1 {
		b.Fatalf("actual-call reads=%d, want one read per query", reader.outBatch)
	}
	b.ReportMetric(float64(reader.outBatch)/float64(b.N), "reads/op")
}

// TestCallConsistencyCompleteEmptyRead distinguishes missing evidence from exhausted read budgets.
func TestCallConsistencyCompleteEmptyRead(t *testing.T) {
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "target", IsResolved: true}.ToNodeID()
	binding := &basetypes.Edge{From: target, To: "value", Kind: basetypes.EdgeReturnsTo,
		Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCallSiteID: "site"}}
	for _, test := range []struct {
		name   string
		budget Budget
		code   string
	}{
		{"complete empty", Budget{MaxEdges: 1, MaxStates: 1}, gapCallSiteMissing},
		{"no owner budget", Budget{MaxEdges: 1}, basetypes.GapValueContextBudget},
		{"no edge budget", Budget{MaxStates: 1}, basetypes.GapValueContextBudget},
	} {
		t.Run(test.name, func(t *testing.T) {
			checker := newCallConsistency(newContextGraphView(graph_memory.New()), Policy{Budget: test.budget})
			for range 2 {
				edges, gaps, err := checker.filter(t.Context(), []*basetypes.Edge{binding})
				require.NoError(t, err)
				require.Len(t, edges, 1)
				require.True(t, basetypes.IsCandidateValueEdge(edges[0]))
				require.Len(t, gaps, 1)
				require.Equal(t, test.code, gaps[0].Code)
			}
		})
	}
}

// TestOverlayPreservesInvocationSlots keeps complete and missing identities distinct without changing base facts.
func TestOverlayPreservesInvocationSlots(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store graph_store.Store = graph_memory.New()
			if backend == "sqlite" {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "slots.sqlite"))
				require.NoError(t, err)
				t.Cleanup(func() { require.NoError(t, db.Close()) })
				store = db
			}
			facts := EnrichedFactSet{}
			for _, site := range []string{"outer", "nested", ""} {
				for slot := range 2 {
					meta := map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaCalleeTarget: "callee",
						basetypes.MetaReturnPosition: slot, basetypes.MetaCandidate: true, basetypes.MetaValueProof: basetypes.ValueProofCandidate}
					if site != "" {
						meta[basetypes.MetaCallSiteID], meta[basetypes.MetaOccurrenceID] = site, site+":occurrence"
					}
					facts.Edges = append(facts.Edges, &basetypes.Edge{From: "callee", To: "result", Kind: basetypes.EdgeReturnsTo,
						SourceFile: "flow.go", Line: 7, SourceCol: 5, Origin: basetypes.OriginASTInferred, Meta: meta})
				}
			}
			view, err := NewGraphViewWithFacts(store, facts)
			require.NoError(t, err)
			rows, err := view.ContextReader().GetOutEdgesContext(t.Context(), "callee")
			require.NoError(t, err)
			require.Len(t, rows, len(facts.Edges))
			byIdentity := map[string]*basetypes.Edge{}
			for _, row := range rows {
				key := fmt.Sprint(row.Meta[basetypes.MetaCallSiteID], ":", row.Meta[basetypes.MetaReturnPosition])
				require.NotContains(t, byIdentity, key)
				byIdentity[key] = row
			}
			for _, expected := range facts.Edges {
				key := fmt.Sprint(expected.Meta[basetypes.MetaCallSiteID], ":", expected.Meta[basetypes.MetaReturnPosition])
				actual := byIdentity[key]
				require.NotNil(t, actual)
				require.Subset(t, actual.Meta, expected.Meta)
				require.Equal(t, expected.SourceFile, actual.SourceFile)
				require.Equal(t, expected.Line, actual.Line)
				require.Equal(t, expected.SourceCol, actual.SourceCol)
			}
			base, err := store.GetOutEdgesContext(t.Context(), "callee")
			require.NoError(t, err)
			require.Empty(t, base)
		})
	}
}
