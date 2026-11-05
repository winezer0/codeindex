package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/resolver/dataflow/externalflow"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestUnknownCallbackSlotQueryGap keeps an unbound callback visible without inventing a path.
func TestUnknownCallbackSlotQueryGap(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store, reopen := callableParameterStore(t, backend)
			scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
			require.NoError(t, err)
			if backend == "sqlite" {
				writer, ok := store.(graph_store.RepoIndexStateWriter)
				require.True(t, ok)
				require.NoError(t, writer.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}))
			}
			id := func(kind basetypes.NodeKind, name string) string {
				return (basetypes.ToNode{NodeKind: kind, Name: name, ScopeID: scopeID, IsResolved: true}).ToNodeID()
			}
			owner, callback := id(basetypes.KindFunction, "owner"), id(basetypes.KindClosure, "callback")
			parameter, source, result := id(basetypes.KindParam, "parameter"), id(basetypes.KindLocal, "source"), id(basetypes.KindLocal, "result")
			for _, node := range []*basetypes.Node{
				{ID: owner, Kind: basetypes.KindFunction}, {ID: callback, Kind: basetypes.KindClosure},
				{ID: parameter, Kind: basetypes.KindParam}, {ID: source, Kind: basetypes.KindLocal}, {ID: result, Kind: basetypes.KindLocal},
			} {
				node.Name = basetypes.ToNodeFromID(node.ID).Name
				node.ScopeID, node.WorkspaceID, node.RepoPrefix, node.ProjectID = scopeID, "workspace", "repo", "."
				require.NoError(t, store.AddNodeContext(t.Context(), node))
			}
			require.NoError(t, store.AddEdgeContext(t.Context(), &basetypes.Edge{From: parameter, To: callback, Kind: basetypes.EdgeParamOf}))
			target := (basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "external", ScopeID: scopeID, Language: basetypes.LanguageJavaScript}).ToNodeID()
			call := &basetypes.Edge{From: owner, To: target, Kind: basetypes.EdgeCalls, SourceFile: "flow.js", Line: 3, SourceCol: 4}
			invocation := externalflow.Invocation{Call: call,
				Arguments: []*basetypes.Edge{{From: callback, To: target, Kind: basetypes.EdgeArgOf}, {From: source, To: target, Kind: basetypes.EdgeArgOf}},
				Results:   []*basetypes.Edge{{From: target, To: result, Kind: basetypes.EdgeReturnsTo}}}
			_, err = externalflow.Materialize(t.Context(), store, []externalflow.Invocation{invocation}, externalflow.Policy{
				ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil },
			})
			require.NoError(t, err)
			check := func() {
				engine, err := traverse.NewEngine(t.Context(), store)
				require.NoError(t, err)
				for _, direction := range []querypolicy.Direction{querypolicy.DirectionForward, querypolicy.DirectionReverse} {
					request := graphquery.QueryRequest{Starts: []string{source}, Targets: []string{result}, Direction: direction, Policy: querypolicy.Policy{Profile: basetypes.FlowTaint}}
					if direction == querypolicy.DirectionReverse {
						request.Starts, request.Targets = request.Targets, request.Starts
					}
					answer, err := engine.QueryContext(t.Context(), request)
					require.NoError(t, err)
					require.False(t, answer.Truncated)
					require.Empty(t, answer.Paths)
					found := false
					for _, gap := range answer.Gaps {
						found = found || (gap.Code == basetypes.GapValueDefinitionMissing && gap.Diagnostic != nil && gap.Diagnostic.NodeID == parameter && gap.Diagnostic.Line == 3 && gap.Diagnostic.Column == 4)
					}
					require.True(t, found, "%s query lost the unbound callback diagnostic", direction)
				}
			}
			check()
			store = reopen()
			check()
		})
	}
}
