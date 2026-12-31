package externalflow

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// TestStateDependenciesRemainOpaque binds actual mutation inputs without proving a callback or safe return.
func TestStateDependenciesRemainOpaque(t *testing.T) {
	for _, name := range []string{"complete", "scope", "scope error", "budget", "edge", "diagnostic"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner := executionTestNode(t, "owner", basetypes.KindFunction)
			object, payload, output := stateTestNode(t, "object"), stateTestNode(t, "payload"), stateTestNode(t, "output")
			for _, node := range []*basetypes.Node{owner, object, payload, output} {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			call := executionTestCall(owner.ID, owner.ID, "consume", 9)
			call.Meta[basetypes.MetaCallReceiverValues] = []string{object.ID}
			result := graphcopy.CloneEdge(call)
			result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, owner.ID, output.ID
			result.Meta[basetypes.MetaReturnPosition], result.Meta[basetypes.MetaCallerCallable] = 0, owner.ID
			pass := materializer{graph: graph, stateDependencies: map[string]map[string]bool{}, policy: Policy{
				ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }}}
			require.NoError(t, pass.noteReceiverMutation(call, Invocation{}, object.ID, []string{payload.ID, payload.ID, output.ID}))
			sentinel := errors.New("dependency unavailable")
			switch name {
			case "scope":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, nil }
			case "scope error":
				pass.policy.ValuesMatchOwner = func(context.Context, string, []string) (bool, error) { return false, sentinel }
			case "budget":
				pass.policy.Admit = func(string) error { return sentinel }
			case "edge", "diagnostic":
				pass.graph = callbackWriteFailure{ContextGraphWriter: graph, mode: name, err: sentinel}
			}
			err := pass.bindStateDependencies(t.Context(), Invocation{Call: call, Results: []*basetypes.Edge{result}})
			if name != "complete" && name != "scope" {
				require.ErrorIs(t, err, sentinel)
				return
			}
			require.NoError(t, err)
			edges, err := graph.GetInEdgesContext(t.Context(), output.ID)
			require.NoError(t, err)
			if name == "scope" {
				require.Empty(t, edges)
				return
			}
			got := map[string]bool{}
			for _, edge := range edges {
				got[edge.From] = true
				require.Equal(t, basetypes.EdgeValueFlow, edge.Kind)
				require.Equal(t, true, edge.Meta[basetypes.MetaCandidate])
				require.Equal(t, basetypes.ValueAssumptionOpaqueCall, edge.Meta[basetypes.MetaValueAssumption])
				require.Nil(t, edge.Meta[basetypes.MetaOpaqueCallbackInvocation])
				require.Equal(t, "consume", edge.Meta[basetypes.MetaCallSiteID])
			}
			require.Equal(t, map[string]bool{object.ID: true, payload.ID: true}, got)
		})
	}
}

// TestConstrainOpaqueReturnRequiresAdmittedModel rejects stale, unproved and cross-occurrence annotations.
func TestConstrainOpaqueReturnRequiresAdmittedModel(t *testing.T) {
	for _, name := range []string{"exact", "unadmitted", "wrong slot", "other occurrence", "stale version", "write error"} {
		t.Run(name, func(t *testing.T) {
			graph := graph_memory.New()
			owner, output := executionTestNode(t, "owner", basetypes.KindFunction), stateTestNode(t, "output")
			require.NoError(t, graph.AddNodeContext(t.Context(), owner))
			require.NoError(t, graph.AddNodeContext(t.Context(), output))
			call := stateTestCall("Get", "Request", 4)
			call.From = owner.ID
			call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
			call.Meta[basetypes.MetaCallSiteID], call.Meta[basetypes.MetaOccurrenceID] = "get", "get"
			target := basetypes.ToNodeFromID(call.To)
			target.ScopeID = owner.ScopeID
			call.To = target.ToNodeID()
			external, err := graph_store.MaterializeResolvedNode(target)
			require.NoError(t, err)
			external.WorkspaceID, external.ProjectID, external.RepoPrefix = owner.WorkspaceID, owner.ProjectID, owner.RepoPrefix
			require.NoError(t, graph.AddNodeContext(t.Context(), external))
			call.To = external.ID
			model := modelForInvocation(Invocation{Call: call, Callee: external})
			require.NotNil(t, model)
			result := graphcopy.CloneEdge(call)
			result.Kind, result.From, result.To = basetypes.EdgeReturnsTo, call.To, output.ID
			result.Meta[basetypes.MetaCallerCallable], result.Meta[basetypes.MetaReturnPosition] = owner.ID, 0
			result.Meta[basetypes.MetaCandidate], result.Meta[basetypes.MetaValueAssumption] = true, basetypes.ValueAssumptionOpaqueCall
			result.Meta[basetypes.MetaContentModel], result.Meta[basetypes.MetaContentModelVersion], result.Meta[basetypes.MetaIndependentReturn] = model.ID, model.Version, true
			sentinel := errors.New("return persistence unavailable")
			switch name {
			case "unadmitted":
				delete(result.Meta, basetypes.MetaIndependentReturn)
			case "wrong slot":
				result.Meta[basetypes.MetaReturnPosition] = 2
			case "other occurrence":
				result.Meta[basetypes.MetaOccurrenceID] = "other"
			case "stale version":
				result.Meta[basetypes.MetaContentModelVersion] = -1
			}
			if name == "write error" {
				_, err := ConstrainOpaqueReturn(t.Context(), callbackWriteFailure{ContextGraphWriter: graph, mode: "edge", err: sentinel}, call, external, result)
				require.ErrorIs(t, err, sentinel)
				return
			}
			changed, err := ConstrainOpaqueReturn(t.Context(), graph, call, external, result)
			require.NoError(t, err)
			require.Equal(t, name == "exact", changed)
			if changed {
				edges, err := graph.GetInEdgesContext(t.Context(), output.ID)
				require.NoError(t, err)
				require.Len(t, edges, 1)
				require.Equal(t, basetypes.ValueProofCandidate, edges[0].Meta[basetypes.MetaValueProof])
				require.Equal(t, basetypes.ValueAssumptionOpaqueCall, edges[0].Meta[basetypes.MetaValueAssumption])
				require.Equal(t, true, edges[0].Meta[basetypes.MetaCandidate])
			}
		})
	}
}

// TestOpaqueOutputPublicMaterializationUsesOriginalCall exercises PHP port discovery and actual occurrence joins.
func TestOpaqueOutputPublicMaterializationUsesOriginalCall(t *testing.T) {
	graph := graph_memory.New()
	caller, emitter := executionTestNode(t, "caller", basetypes.KindFunction), executionTestNode(t, "emit", basetypes.KindMethod)
	caller.Language, emitter.Language = basetypes.LanguagePHP, basetypes.LanguagePHP
	caller.InitNodeID()
	emitter.InitNodeID()
	for _, node := range []*basetypes.Node{caller, emitter} {
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
	}
	call := executionTestCall(caller.ID, "", "actual", 3)
	call.SetTarget(basetypes.ToNode{Name: "emit", NodeKind: basetypes.KindFunction, Language: basetypes.LanguagePHP})
	require.NoError(t, graph.AddEdgeContext(t.Context(), call))
	ports, reads := map[string]bool{}, map[string]bool{}
	for _, name := range []string{"port1", "port2", "read1", "read2", "marker1", "marker2", "ignored"} {
		node := stateTestNode(t, name)
		switch name[:4] {
		case "port":
			node.Meta[basetypes.MetaCallerCallable], node.Meta[basetypes.MetaPossibleOutputPort] = emitter.ID, true
			ports[node.ID] = true
		case "read", "mark":
			node.Meta[basetypes.MetaCallerCallable], node.Meta[basetypes.MetaPossibleOutputCalls] = caller.ID, []any{"actual"}
			if name[:4] == "mark" {
				node.Meta[basetypes.MetaPossibleOutputCallMarker] = true
			} else {
				reads[node.ID] = true
			}
		}
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
	}
	_, err := Materialize(t.Context(), graph, nil, Policy{ValuesMatchOwner: func(context.Context, string, []string) (bool, error) { return true, nil }, Admit: func(string) error { return nil }})
	require.NoError(t, err)
	for id := range reads {
		edges, err := graph.GetInEdgesContext(t.Context(), id)
		require.NoError(t, err)
		require.NotEmpty(t, edges)
		for _, edge := range edges {
			require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
			require.Equal(t, "actual", edge.Meta[basetypes.MetaOccurrenceID])
		}
	}
	for id := range ports {
		edges, err := graph.GetOutEdgesContext(t.Context(), id)
		require.NoError(t, err)
		require.NotEmpty(t, edges)
	}
}
