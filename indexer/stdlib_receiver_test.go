package indexer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestIndexCtx_GoStdlibResponseWriterWrite verifies structured stdlib receiver resolution end to end.
func TestIndexCtx_GoStdlibResponseWriterWrite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping standard-library indexer fixture in short mode")
	}
	fixture := NewRepoFixture().
		SetGoMod("example.com/httpaudit").
		AddGoFiles(map[string]string{
			"handler.go": `package main

import "net/http"

func Handler(w http.ResponseWriter) {
	_, _ = w.Write([]byte("ok"))
}
`,
		})

	graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
	handlers := FindNodesByName(graph, "Handler")
	require.Len(t, handlers, 1)

	var call *basetypes.Edge
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), graph, handlers[0].ID) {
		if edge != nil && edge.Kind == basetypes.EdgeCalls {
			call = edge
			break
		}
	}
	require.NotNil(t, call, "Handler must retain the ResponseWriter.Write call")
	require.False(t, basetypes.IsUnresolvedTarget(call.To), "ResponseWriter.Write must be materialized")
	require.Equal(t, basetypes.ModuleStandardLibrary, call.TargetModuleClass)
	require.Equal(t, basetypes.OriginASTResolved, call.Origin)

	target := graph_testutil.Node(t, context.Background(), graph, call.To)
	require.NotNil(t, target)
	require.Equal(t, basetypes.KindMethod, target.Kind)
	require.Equal(t, "Write", target.Name)
	require.Equal(t, "net/http", target.PkgName)
	require.Equal(t, "ResponseWriter", target.TypeName)
	require.Equal(t, "net/http.ResponseWriter.Write", target.QualName)
	require.Equal(t, basetypes.ModuleStandardLibrary, target.ModuleClass)
}
