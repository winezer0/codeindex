package indexer_test

import (
	"context"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCrossFileJavaCommandFixture indexes common Java command execution examples.
func TestIndexCrossFileJavaCommandFixture(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping cross-file indexer fixture in short mode")
	}
	idx, graph := NewIndexerForTest(t, DefaultConfig())
	defer idx.Close()

	result, err := idx.IndexCtx(t.Context(), crossFileFixturePath(t))
	require.NoError(t, err)
	require.Greater(t, result.FileCount, 10)

	controller := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.controller.CommandController.handle")
	runtimeMethod := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.CommandService.executeRuntime")
	runtimeLocalMethod := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.CommandService.executeRuntimeThroughLocal")
	processMethod := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.CommandService.executeProcessBuilder")
	interfaceMethod := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.CommandExecutor.execute")
	implementation := graph_testutil.NodeByQualName(t, context.Background(), graph, "example.crossfile.service.ProcessCommandExecutor.execute")
	require.NotNil(t, controller)
	require.NotNil(t, runtimeMethod)
	require.NotNil(t, runtimeLocalMethod)
	require.NotNil(t, processMethod)
	require.NotNil(t, interfaceMethod)
	require.NotNil(t, implementation)

	assert.True(t, hasCallPath(graph, controller.QualName, runtimeMethod.QualName))
	assert.True(t, hasCallPath(graph, controller.QualName, runtimeLocalMethod.QualName))
	assert.True(t, hasCallPath(graph, controller.QualName, processMethod.QualName))
	assert.True(t, hasCallPath(graph, controller.QualName, interfaceMethod.QualName))

	runtimeExec := findBuiltin(graph, "java.lang.Runtime", "Runtime.exec")
	processStart := findBuiltin(graph, "ProcessBuilder", "ProcessBuilder.start")
	require.NotNil(t, runtimeExec)
	require.NotNil(t, processStart)
	assert.True(t, hasCallPathToNode(graph, controller.ID, runtimeExec.ID))
	assert.True(t, hasCallPathToNode(graph, controller.ID, processStart.ID))

	if !hasCallPath(graph, interfaceMethod.QualName, implementation.QualName) {
		t.Log("Java interface dispatch remains unresolved in the current resolver")
	}
}

func findBuiltin(graph graph_store.Store, packageName, name string) *basetypes.Node {
	for _, node := range graph_testutil.AllNodesNoT(context.Background(), graph) {
		if node != nil && isCallableNodeKind(node.Kind) &&
			(node.PkgName == packageName || strings.HasSuffix(node.PkgName, "."+packageName)) &&
			(node.Name == name || strings.HasSuffix(node.QualName, "."+name)) {
			return node
		}
	}
	return nil
}

// isCallableNodeKind accepts legacy and concrete callable node kinds in persisted graphs.
func isCallableNodeKind(kind basetypes.NodeKind) bool {
	return kind == basetypes.KindFunction || kind == basetypes.KindMethod
}

func hasCallPathToNode(graph graph_store.Store, fromID, toID string) bool {
	queue := []string{fromID}
	visited := map[string]bool{fromID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, edge := range graph_testutil.OutEdgesNoT(context.Background(), graph, current) {
			if edge == nil || edge.Kind != basetypes.EdgeCalls || visited[edge.To] {
				continue
			}
			if edge.To == toID {
				return true
			}
			visited[edge.To] = true
			queue = append(queue, edge.To)
		}
	}
	return false
}
