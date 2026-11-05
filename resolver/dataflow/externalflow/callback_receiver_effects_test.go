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
)

func TestDeferredCallbackEffectsRespectReceiverAndCallIdentity(t *testing.T) {
	graph := graph_memory.New()
	ctx := t.Context()
	for _, id := range []string{"owner", "source", "after", "before", "foreign", "other", "missing", "alias", "alias-result", "future-alias", "future-result"} {
		require.NoError(t, graph.AddNodeContext(ctx, &basetypes.Node{ID: id, Kind: basetypes.KindLocal, Name: id, Meta: map[string]any{basetypes.MetaLoopDepth: 0}}))
	}
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "closure", To: "source", Kind: basetypes.EdgeCaptures}))
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "root", To: "access", Kind: basetypes.EdgeValueFlow, SourceFile: "flow.js", Meta: map[string]any{basetypes.MetaValueAccess: basetypes.ValueAccessRead, basetypes.MetaCallerCallable: "owner"}}))
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "root", To: "alias", Kind: basetypes.EdgeValueFlow, SourceFile: "flow.js", Line: 4}))
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "root", To: "future-alias", Kind: basetypes.EdgeValueFlow, SourceFile: "flow.js", Line: 9}))
	registration := Invocation{Call: &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: 3, SourceCol: 1, Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{"access"}, basetypes.MetaCallSiteID: "registration", basetypes.MetaOccurrenceID: "registration.1"}}}
	later := func(owner, file, result string, line int, occurrence string) Invocation {
		return Invocation{Call: &basetypes.Edge{From: owner, SourceFile: file, Line: line, SourceCol: 1, Meta: map[string]any{basetypes.MetaCallSiteID: result, basetypes.MetaOccurrenceID: occurrence}}, Results: []*basetypes.Edge{{To: result}}}
	}
	pass := materializer{graph: graph, policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}, stateReceivers: map[string][]Invocation{
		"root":         {later("owner", "flow.js", "after", 4, "after.1"), later("owner", "flow.js", "before", 2, "before.1"), later("other-owner", "flow.js", "foreign", 4, "foreign.1"), later("owner", "other.js", "other", 4, "other.1"), later("owner", "flow.js", "missing", 4, "")},
		"another-root": {later("owner", "flow.js", "other", 4, "other.1")},
		"alias":        {later("owner", "flow.js", "alias-result", 5, "alias.1")},
		"future-alias": {later("owner", "flow.js", "future-result", 5, "future.1")},
	}}
	require.NoError(t, pass.callbackDeferredReceiverEffects(ctx, registration, "closure"))
	edges, err := graph_store.ReadOutEdgesStrict(ctx, graph, "source")
	require.NoError(t, err)
	require.Len(t, edges, 2)
	targets := make([]string, 0, len(edges))
	for _, edge := range edges {
		targets = append(targets, edge.To)
		require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
		require.Equal(t, basetypes.ValueAssumptionOpaqueCallback, edge.Meta[basetypes.MetaValueAssumption])
	}
	require.ElementsMatch(t, []string{"after", "alias-result"}, targets)
	result, err := graph_store.ReadNodeStrict(ctx, graph, "after")
	require.NoError(t, err)
	diagnostics, err := basetypes.ValueFlowDiagnostics(result)
	require.NoError(t, err)
	require.Equal(t, []basetypes.StageDiagnostic{{Code: basetypes.GapOpaqueValueFlow, FilePath: "flow.js", Symbol: "owner", NodeID: "after", Line: 3, Column: 1, Count: 1}}, diagnostics)
}

// TestDeferredCallbackMayRepeat preserves candidates across loops and unknown positions.
func TestDeferredCallbackMayRepeat(t *testing.T) {
	for _, test := range []struct {
		name                                                 string
		registrationLine, registrationCol, callLine, callCol int
		mayRepeat, want                                      bool
	}{
		{"earlier without loop", 5, 20, 5, 10, false, false},
		{"earlier in loop", 5, 20, 5, 10, true, true},
		{"unknown registration column", 5, 0, 5, 10, false, true},
		{"unknown call line", 5, 20, 0, 0, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "result", Kind: basetypes.KindLocal}))
			pass := materializer{graph: graph, policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}, stateReceivers: map[string][]Invocation{
				"receiver": {{Call: &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: test.callLine, SourceCol: test.callCol, Meta: map[string]any{basetypes.MetaCallSiteID: "later", basetypes.MetaOccurrenceID: "later.1"}}, Results: []*basetypes.Edge{{To: "result"}}}},
			}}
			registration := &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: test.registrationLine, SourceCol: test.registrationCol}
			capture := []*basetypes.Edge{{From: "closure", To: "captured", Kind: basetypes.EdgeCaptures}}
			require.NoError(t, pass.callbackAliasEffects(t.Context(), registration, "closure", capture, callbackReceiverAlias{id: "receiver", mayRepeat: test.mayRepeat}))
			edges, err := graph_store.ReadOutEdgesStrict(t.Context(), graph, "captured")
			require.NoError(t, err)
			require.Equal(t, test.want, len(edges) > 0)
		})
	}
}

// TestCallbackOwnerMayRepeat treats missing or unreadable loop metadata conservatively.
func TestCallbackOwnerMayRepeat(t *testing.T) {
	for _, test := range []struct {
		name  string
		depth any
		want  bool
	}{
		{"no loop", 0, false},
		{"loop", 1, true},
		{"serialized no loop", float64(0), false},
		{"serialized loop", float64(1), true},
		{"missing", nil, true},
		{"invalid", "unknown", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "owner", Meta: map[string]any{basetypes.MetaLoopDepth: test.depth}}))
			pass := materializer{graph: graph}
			mayRepeat, err := pass.callbackOwnerMayRepeat(t.Context(), "owner")
			require.NoError(t, err)
			require.Equal(t, test.want, mayRepeat)
		})
	}
}

// TestDeferredCallbackAliasSameLineOrder rejects only proven future assignments.
func TestDeferredCallbackAliasSameLineOrder(t *testing.T) {
	for _, test := range []struct {
		name                                   string
		aliasLine, aliasCol, callLine, callCol int
		want                                   bool
	}{
		{"later on same line", 5, 30, 5, 10, false},
		{"earlier on same line", 5, 10, 5, 30, true},
		{"unknown alias column", 5, 0, 5, 10, true},
		{"unknown call column", 5, 30, 5, 0, true},
		{"later line", 6, 1, 5, 30, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "result", Kind: basetypes.KindLocal}))
			pass := materializer{graph: graph, policy: Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}, stateReceivers: map[string][]Invocation{
				"alias": {{Call: &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: test.callLine, SourceCol: test.callCol, Meta: map[string]any{basetypes.MetaCallSiteID: "later", basetypes.MetaOccurrenceID: "later.1"}}, Results: []*basetypes.Edge{{To: "result"}}}},
			}}
			call := &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: 2, SourceCol: 1}
			capture := []*basetypes.Edge{{From: "closure", To: "captured", Kind: basetypes.EdgeCaptures}}
			require.NoError(t, pass.callbackAliasEffects(t.Context(), call, "closure", capture, callbackReceiverAlias{id: "alias", line: test.aliasLine, column: test.aliasCol}))
			edges, err := graph_store.ReadOutEdgesStrict(t.Context(), graph, "captured")
			require.NoError(t, err)
			require.Equal(t, test.want, len(edges) > 0)
		})
	}
}

// TestCallbackAliasEarlierRetainsUnknownTiming checks conservative ordering across alternate aliases.
func TestCallbackAliasEarlierRetainsUnknownTiming(t *testing.T) {
	require.True(t, callbackAliasMayBeEarlier(callbackReceiverAlias{line: 5}, callbackReceiverAlias{line: 5, column: 10}))
	require.False(t, callbackAliasMayBeEarlier(callbackReceiverAlias{line: 5, column: 10}, callbackReceiverAlias{line: 5}))
	require.True(t, callbackAliasMayBeEarlier(callbackReceiverAlias{line: 4, column: 20}, callbackReceiverAlias{line: 5, column: 10}))
}

// TestUnknownCallbackParameterPositionReportsIncomplete avoids silently losing an unbound parameter.
func TestUnknownCallbackParameterPositionReportsIncomplete(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			if backend == "memory" {
				graph := graph_memory.New()
				checkUnknownCallbackParameter(t, graph)
				checkUnknownCallbackDiagnostics(t, graph)
				return
			}
			path := filepath.Join(t.TempDir(), "callback.sqlite")
			graph, err := graph_sqlite.Open(path)
			require.NoError(t, err)
			checkUnknownCallbackParameter(t, graph)
			require.NoError(t, graph.Close())
			graph, err = graph_sqlite.Open(path)
			require.NoError(t, err)
			defer func() { require.NoError(t, graph.Close()) }()
			checkUnknownCallbackDiagnostics(t, graph)
		})
	}
}

// checkUnknownCallbackParameter materializes an unpositioned callback parameter.
func checkUnknownCallbackParameter(t *testing.T, graph graph_store.Store) {
	t.Helper()
	ctx := t.Context()
	callbackID := (basetypes.ToNode{NodeKind: basetypes.KindClosure, Name: "callback", IsResolved: true}).ToNodeID()
	for _, node := range []*basetypes.Node{
		{ID: "owner", Kind: basetypes.KindFunction},
		{ID: callbackID, Kind: basetypes.KindClosure},
		{ID: "parameter", Kind: basetypes.KindParam},
		{ID: "argument", Kind: basetypes.KindLocal},
		{ID: "receiver", Kind: basetypes.KindLocal},
		{ID: "result", Kind: basetypes.KindLocal},
	} {
		require.NoError(t, graph.AddNodeContext(ctx, node))
	}
	require.NoError(t, graph.AddEdgeContext(ctx, &basetypes.Edge{From: "parameter", To: basetypes.ToNodeFromID(callbackID).ToNodeID(), Kind: basetypes.EdgeParamOf}))
	pass := materializer{graph: graph}
	invocation := Invocation{
		Call:      &basetypes.Edge{From: "owner", SourceFile: "flow.js", Line: 3, SourceCol: 4, Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{"receiver"}}},
		Arguments: []*basetypes.Edge{{From: "argument"}}, Results: []*basetypes.Edge{{To: "result"}},
	}
	require.NoError(t, pass.callbackArguments(ctx, invocation, nil, callbackID))
	require.NoError(t, pass.callbackArguments(ctx, invocation, nil, callbackID))
}

// checkUnknownCallbackDiagnostics checks persisted evidence and idempotent replay.
func checkUnknownCallbackDiagnostics(t *testing.T, graph graph_store.Store) {
	t.Helper()
	ctx := t.Context()
	for _, id := range []string{"owner", "parameter", "argument", "receiver", "result"} {
		node, err := graph_store.ReadNodeStrict(ctx, graph, id)
		require.NoError(t, err)
		diagnostics, err := basetypes.ValueFlowDiagnostics(node)
		require.NoError(t, err)
		require.Contains(t, diagnostics, basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, FilePath: "flow.js", Symbol: "owner", NodeID: "parameter", Line: 3, Column: 4, Count: 1})
		require.Len(t, diagnostics, 1)
	}
}
