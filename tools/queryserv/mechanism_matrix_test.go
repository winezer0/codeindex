package queryserv

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type mechanismCase struct {
	name, gap string
	kind      basetypes.EdgeKind
	meta      map[string]any
}

// mechanismCases describes query-fact contracts, not parser support for every language.
func mechanismCases() []mechanismCase {
	return []mechanismCase{
		{"field bound", analysiscontract.GapAccessValueFlowUnproven, basetypes.EdgeWrites, map[string]any{basetypes.MetaMemoryLocation: "heap:one", basetypes.MetaFieldPath: "host"}},
		{"container bound", analysiscontract.GapAccessValueFlowUnproven, basetypes.EdgeWrites, map[string]any{basetypes.MetaMemoryLocation: "heap:one", basetypes.MetaContainerKey: "key"}},
		{"memory absent", analysiscontract.GapAccessValueFlowUnproven, basetypes.EdgeWrites, nil},
		{"field absent", "missing_field_binding", basetypes.EdgeWrites, map[string]any{basetypes.MetaMemoryLocation: "heap:one", basetypes.MetaFieldPath: ""}},
		{"container absent", "missing_container_binding", basetypes.EdgeWrites, map[string]any{basetypes.MetaMemoryLocation: "heap:one", basetypes.MetaContainerKey: ""}},
		{"callback unsupported", "callback_context_unsupported", basetypes.EdgeCaptures, nil},
		{"async unsupported", "async_context_unsupported", basetypes.EdgeSpawns, nil},
	}
}

// TestMechanismEvidenceBackendMatrix verifies classification and explicit gaps on both stores.
func TestMechanismEvidenceBackendMatrix(t *testing.T) {
	for _, test := range mechanismCases() {
		t.Run(test.name, func(t *testing.T) {
			var baseline toolscontract.FlowPathResult
			for _, backend := range []string{"memory", "sqlite"} {
				service, request := mechanismService(t, backend, test)
				result, err := service.QueryFlowPaths(t.Context(), request)
				require.NoError(t, err)
				result = normalizeParityRevision(t, result).(toolscontract.FlowPathResult)
				if backend == "memory" {
					baseline = result
				} else {
					require.Equal(t, baseline, result)
				}
				if test.gap == "" {
					require.Len(t, result.Paths, 1)
					require.Equal(t, toolscontract.FlowPathVerified, result.Paths[0].Classification)
				} else {
					require.Empty(t, result.Paths)
					require.True(t, flowResultHasGap(result, test.gap), "%+v", result)
					foundBoundary := false
					for _, gap := range result.Gaps {
						if gap.Code == test.gap && gap.BoundaryEdge != nil {
							require.Equal(t, analysiscontract.GapScopeRoot, gap.Scope)
							require.Equal(t, test.kind, gap.BoundaryEdge.Kind)
							foundBoundary = true
						}
					}
					require.True(t, foundBoundary, "missing triggering edge for %s", test.gap)
				}
				// Wrong sink slots cannot borrow the otherwise valid propagation.
				request.TargetArgIndexes = map[string][]int{request.TargetIDs[0]: {2}}
				wrong, err := service.QueryFlowPaths(t.Context(), request)
				require.NoError(t, err)
				require.Empty(t, wrong.Paths)
			}
		})
	}
}

// mechanismService builds controlled facts to isolate traversal/storage semantics.
func mechanismService(tb testing.TB, backend string, test mechanismCase) (*Service, toolscontract.FlowPathRequest) {
	tb.Helper()
	nodes := []*basetypes.Node{node("source", basetypes.KindFunction, "Source", "flow.go", 1),
		node("value", basetypes.KindLocal, "value", "flow.go", 2), node("field", basetypes.KindField, "field", "flow.go", 3),
		node("sink", basetypes.KindFunction, "Sink", "flow.go", 4)}
	meta := map[string]any{basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "handler:1"}
	for key, value := range test.meta {
		meta[key] = value
	}
	edges := []*basetypes.Edge{
		{From: "source", To: "value", Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "handler:1"}},
		{From: "value", To: "field", Kind: test.kind, Meta: meta},
		{From: "field", To: "sink", Kind: basetypes.EdgeArgOf, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: "handler:1"}},
	}
	for _, edge := range edges {
		edge.Origin = basetypes.OriginASTInferred
		basetypes.EnsureCallSiteIdentity(edge)
	}
	applyQuerySQLiteScope(tb, nodes, edges)
	var store graph_store.Store = graph_memory.New()
	if backend == "sqlite" {
		sqlite, err := graph_sqlite.Open(filepath.Join(tb.TempDir(), "mechanism.sqlite"))
		require.NoError(tb, err)
		tb.Cleanup(func() { require.NoError(tb, sqlite.Close()) })
		registerQuerySQLiteContract(tb, sqlite)
		store = sqlite
	}
	require.NoError(tb, store.AddBatchContext(context.Background(), nodes, edges))
	service, err := NewService(store)
	require.NoError(tb, err)
	return service, toolscontract.FlowPathRequest{
		SourceIDs: []string{nodes[0].ID},
		TargetIDs: []string{nodes[3].ID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{nodes[0].ID: {0}},
			TargetArgIndexes:    map[string][]int{nodes[3].ID: {3}},
			MaxDepth:            5,
			Limit:               4,
			ScanBudget:          32,
		},
	}
}

// BenchmarkMechanismQuery records warm bounded-query costs separately from index construction.
func BenchmarkMechanismQuery(b *testing.B) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, test := range mechanismCases() {
			b.Run(backend+"/"+test.name, func(b *testing.B) {
				service, request := mechanismService(b, backend, test)
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					_, err := service.QueryFlowPaths(b.Context(), request)
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
