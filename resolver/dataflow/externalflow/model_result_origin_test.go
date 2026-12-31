package externalflow

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// modelOriginInvocation retains independent actual call, argument and return identities.
func modelOriginInvocation(t *testing.T, graph graph_store.ContextGraphWriter) Invocation {
	t.Helper()
	handler := executionTestNode(t, "handler", basetypes.KindFunction)
	source := stateTestNode(t, "host")
	destination := stateTestNode(t, "command")
	arity := basetypes.ExactArity(2)
	callee := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Sprintf", PkgName: "fmt", Language: basetypes.LanguageGo,
		SystemLayer: basetypes.SystemLayerStdlib, ArgCount: &arity, ScopeID: handler.ScopeID, WorkspaceID: handler.WorkspaceID,
		ProjectID: handler.ProjectID, RepoPrefix: handler.RepoPrefix, ModuleClass: basetypes.ModuleStandardLibrary}
	callee.InitNodeID()
	require.NoError(t, graph.AddBatchContext(t.Context(), []*basetypes.Node{handler, source, destination, callee}, nil))
	owner, input, output, target := handler.ID, source.ID, destination.ID, callee.ID
	meta := map[string]any{basetypes.MetaCallerCallable: owner, basetypes.MetaCalleeTarget: target,
		basetypes.MetaCallSiteID: "format.site", basetypes.MetaOccurrenceID: "format.occurrence"}
	call := &basetypes.Edge{From: owner, To: target, Kind: basetypes.EdgeCalls, SourceFile: "flow.go", Line: 4, SourceCol: 8,
		TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionResolved, ArgCount: &arity,
		Origin: basetypes.OriginASTResolved, Meta: graphcopy.CloneMeta(meta)}
	argument, result := graphcopy.CloneEdge(call), graphcopy.CloneEdge(call)
	argument.From, argument.Kind = input, basetypes.EdgeArgOf
	argument.Meta[basetypes.MetaArgIndex] = 2
	result.From, result.To, result.Kind = target, output, basetypes.EdgeReturnsTo
	result.Meta[basetypes.MetaReturnPosition], result.Meta[basetypes.MetaReturnsToCall] = 0, true
	return Invocation{Call: call, Callee: callee, Arguments: []*basetypes.Edge{argument}, Results: []*basetypes.Edge{result}}
}

// TestModelResultOrigins verifies backend parity, conservative retention and conflict rejection.
func TestModelResultOrigins(t *testing.T) {
	tests := []struct {
		name   string
		change func(Invocation)
		want   string
	}{
		{"exact model", func(Invocation) {}, basetypes.OriginASTResolved},
		{"resolved external call", func(i Invocation) { i.Call.ResolutionState = basetypes.ResolutionExternal }, basetypes.OriginASTResolved},
		{"unresolved call", func(i Invocation) { i.Call.ResolutionState = basetypes.ResolutionUnresolved }, basetypes.OriginASTInferred},
		{"missing site", func(i Invocation) { delete(i.Results[0].Meta, basetypes.MetaCallSiteID) }, basetypes.OriginASTInferred},
		{"missing caller", func(i Invocation) { delete(i.Results[0].Meta, basetypes.MetaCallerCallable) }, basetypes.OriginASTInferred},
		{"missing occurrence", func(i Invocation) { delete(i.Results[0].Meta, basetypes.MetaOccurrenceID) }, basetypes.OriginASTInferred},
		{"missing position", func(i Invocation) { i.Results[0].SourceCol = 0 }, basetypes.OriginASTInferred},
		{"candidate call", func(i Invocation) { i.Call.Meta[basetypes.MetaCandidate] = true }, basetypes.OriginASTInferred},
		{"candidate argument", func(i Invocation) { i.Arguments[0].Meta[basetypes.MetaCandidate] = true }, basetypes.OriginASTInferred},
		{"candidate result", func(i Invocation) { i.Results[0].Meta[basetypes.MetaCandidate] = true }, basetypes.OriginASTInferred},
		{"partial assumption", func(i Invocation) {
			i.Results[0].Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionPartialContent
		}, basetypes.OriginASTInferred},
		{"discharged opaque return", func(i Invocation) {
			i.Results[0].Meta[basetypes.MetaValueAssumption] = basetypes.ValueAssumptionOpaqueCall
			i.Results[0].Meta[basetypes.MetaCandidate] = true
			i.Results[0].Meta[basetypes.MetaValueProof] = basetypes.ValueProofCandidate
		}, basetypes.OriginASTResolved},
		{"wrong caller", func(i Invocation) { i.Results[0].Meta[basetypes.MetaCallerCallable] = "other" }, ""},
		{"wrong occurrence", func(i Invocation) { i.Results[0].Meta[basetypes.MetaOccurrenceID] = "other" }, ""},
		{"wrong site", func(i Invocation) { i.Results[0].Meta[basetypes.MetaCallSiteID] = "other" }, ""},
		{"same line different column", func(i Invocation) { i.Results[0].SourceCol++ }, ""},
		{"wrong target", func(i Invocation) { i.Results[0].Meta[basetypes.MetaCalleeTarget] = i.Call.From }, ""},
		{"wrong argument caller", func(i Invocation) { i.Arguments[0].Meta[basetypes.MetaCallerCallable] = "other" }, ""},
		{"wrong argument occurrence", func(i Invocation) { i.Arguments[0].Meta[basetypes.MetaOccurrenceID] = "other" }, ""},
		{"argument outside arity", func(i Invocation) { i.Arguments[0].Meta[basetypes.MetaArgIndex] = 3 }, ""},
		{"missing return slot", func(i Invocation) { delete(i.Results[0].Meta, basetypes.MetaReturnPosition) }, ""},
		{"other return slot", func(i Invocation) { i.Results[0].Meta[basetypes.MetaReturnPosition] = 1 }, ""},
	}
	for _, backend := range []string{"memory", "sqlite"} {
		for _, tt := range tests {
			t.Run(backend+"/"+tt.name, func(t *testing.T) {
				var graph graph_store.ContextGraphWriter = graph_memory.New()
				if backend == "sqlite" {
					store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "model.sqlite"))
					require.NoError(t, err)
					t.Cleanup(func() { require.NoError(t, store.Close()) })
					graph = store
				}
				invocation := modelOriginInvocation(t, graph)
				tt.change(invocation)
				before := graphcopy.CloneEdge(invocation.Results[0])
				coverage, err := Materialize(t.Context(), graph, []Invocation{invocation}, Policy{
					ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil },
				})
				require.NoError(t, err)
				require.Equal(t, before, invocation.Results[0], "original evidence must remain unchanged")
				rows, err := graph_store.ReadEdgesByKindStrict(t.Context(), graph, basetypes.EdgeValueFlow)
				require.NoError(t, err)
				var edges []*basetypes.Edge
				for edge := range rows {
					edges = append(edges, edge)
				}
				if tt.want == "" {
					require.Empty(t, edges)
					if bindingConflicts(invocation.Call, invocation.Results[0]) {
						require.Empty(t, coverage)
					}
					return
				}
				require.Len(t, edges, 1)
				edge := edges[0]
				require.Equal(t, tt.want, edge.Origin)
				require.Equal(t, invocation.Arguments[0].From, edge.From)
				require.Equal(t, invocation.Results[0].To, edge.To)
				fact := basetypes.DataflowFactFromEdge(edge)
				require.True(t, fact.HasReturnIndex)
				require.Equal(t, 0, fact.ReturnIndex)
				require.Equal(t, invocation.Results[0].Meta[basetypes.MetaCallSiteID], edge.Meta[basetypes.MetaCallSiteID])
				if tt.want == basetypes.OriginASTResolved {
					require.Equal(t, basetypes.ValueProofVerified, fact.ValueProof)
				}
			})
		}
	}
}
