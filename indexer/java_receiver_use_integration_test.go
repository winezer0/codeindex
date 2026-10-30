package indexer_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestJavaReceiverCallAndCalleeUseSurviveIndexing checks the indexed call bridge and callee receiver fact.
func TestJavaReceiverCallAndCalleeUseSurviveIndexing(t *testing.T) {
	graph, _, _ := IndexVulnDemoFixture(t, "ast-binding", DefaultConfig())
	nodes := testutil.AllNodes(t, t.Context(), graph)
	edges := testutil.AllEdges(t, t.Context(), graph)
	nodesByID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		nodesByID[node.ID] = node
	}

	var caller *basetypes.Node
	var targetMethods []*basetypes.Node
	for _, node := range nodes {
		if filepath.Base(node.FilePath) != "ReceiverJava.java" || node.Kind != basetypes.KindMethod {
			continue
		}
		if node.Name == "receiverCaller" {
			caller = node
		}
		if node.Name == "receiverTarget" {
			targetMethods = append(targetMethods, node)
		}
	}
	require.NotNil(t, caller)
	require.Len(t, targetMethods, 2)

	var zeroArgumentTarget, oneArgumentOverload *basetypes.Node
	for _, method := range targetMethods {
		if method.ArgCount == nil || method.ArgCount.Max == nil || method.ArgCount.Min != *method.ArgCount.Max {
			continue
		}
		switch method.ArgCount.Min {
		case 0:
			zeroArgumentTarget = method
		case 1:
			oneArgumentOverload = method
		}
	}
	require.NotNil(t, zeroArgumentTarget)
	require.NotNil(t, oneArgumentOverload)

	var indexedCall *basetypes.Edge
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeCalls || edge.From != caller.ID {
			continue
		}
		target := nodesByID[edge.To]
		if target != nil && target.Name == "receiverTarget" {
			require.Nil(t, indexedCall, "caller has duplicate receiverTarget calls")
			indexedCall = edge
		}
	}
	require.NotNil(t, indexedCall)
	t.Run("same-name overload is filtered by arity", func(t *testing.T) {
		require.Equal(t, zeroArgumentTarget.ID, indexedCall.To)
		require.NotEqual(t, oneArgumentOverload.ID, indexedCall.To)
		require.Equal(t, "ReceiverJava", indexedCall.Meta[basetypes.MetaReceiverType])
	})

	service, err := queryserv.NewServiceWithRoot(graph, otherFixturePath("ast-binding"))
	require.NoError(t, err)
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{
		FilePath: "ReceiverJava.java", AllowedPaths: []string{"ReceiverJava.java"},
	})
	require.NoError(t, err)
	require.Empty(t, result.Gaps)

	var callerReceiver string
	var callerThisUses, targetThisUses []string
	for _, operation := range result.Operations {
		switch {
		case operation.Owner.StartLine == caller.StartLine && operation.Owner.EndLine == caller.EndLine:
			for _, call := range operation.Calls {
				if call.Call.StartLine == indexedCall.Line && call.Call.Text == "value.receiverTarget()" {
					callerReceiver = fmt.Sprintf("%s:%d:%d:%d:%d", call.Receiver.Text, call.Receiver.StartLine, call.Receiver.StartCol, call.Receiver.EndLine, call.Receiver.EndCol)
				}
			}
			for _, receiver := range operation.ReceiverUses {
				callerThisUses = append(callerThisUses, receiver.Text)
			}
		case operation.Owner.StartLine == zeroArgumentTarget.StartLine && operation.Owner.EndLine == zeroArgumentTarget.EndLine:
			for _, receiver := range operation.ReceiverUses {
				targetThisUses = append(targetThisUses, fmt.Sprintf("%s:%d:%d:%d:%d", receiver.Text, receiver.StartLine, receiver.StartCol, receiver.EndLine, receiver.EndCol))
			}
		}
	}
	t.Run("static caller does not acquire an implicit this use", func(t *testing.T) {
		require.Empty(t, callerThisUses)
	})
	for _, test := range []struct {
		name string
		got  []string
		want []string
	}{
		{name: "caller receiver range", got: []string{callerReceiver}, want: []string{"value:7:9:7:14"}},
		{name: "callee this range", got: targetThisUses, want: []string{"this:3:22:3:26"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, test.got)
		})
	}
}
