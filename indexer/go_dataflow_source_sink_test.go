package indexer_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graphtestutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	querytools "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestGoExternalSourceToSinkPath verifies unresolved API boundaries remain queryable after indexing.
func TestGoExternalSourceToSinkPath(t *testing.T) {
	fixture := NewRepoFixture().SetGoMod("example.com/flow").AddFile("handler.go", `package handler

import (
	"os"
	"github.com/gin-gonic/gin"
)

func Read(c *gin.Context) error {
	filePath := c.Query("fpath")
	_, err := os.Open(filePath)
	return err
}
`)
	graph, _, _ := IndexFixture(t, fixture, DefaultConfig())
	service, err := querytools.NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	var sourceIDs, sinkIDs []string
	sourceReturns, sinkArguments := map[string][]int{}, map[string][]int{}
	for _, edge := range graphtestutil.AllEdges(t, context.Background(), graph) {
		if edge == nil {
			continue
		}
		if basetypes.ToNodeFromID(edge.From).SymbolName() == "Query" {
			sourceIDs = append(sourceIDs, edge.From)
			sourceReturns[edge.From] = []int{0}
		}
		if basetypes.ToNodeFromID(edge.To).SymbolName() == "Open" {
			sinkIDs = append(sinkIDs, edge.To)
			sinkArguments[edge.To] = []int{1}
		}
	}
	result, err := service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs: sourceIDs,
		TargetIDs: sinkIDs,
		// Public propagation queries bind the selected API result and argument slots explicitly.
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData, SourceReturnIndexes: sourceReturns, TargetArgIndexes: sinkArguments,
			Language:   "go",
			MaxDepth:   4,
			Limit:      4,
			ScanBudget: 200,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 {
		t.Fatalf("paths=%+v gaps=%+v dataflow=%v", result.Paths, result.Gaps, dataflowSummary(t, graph))
	}
	wantLengths := map[string]int{"Query": 3}
	for _, path := range result.Paths {
		sourceName := basetypes.ToNodeFromID(path.NodeIDs[0]).SymbolName()
		want, ok := wantLengths[sourceName]
		if !ok || len(path.NodeIDs) != want {
			t.Fatalf("source=%q path=%+v", sourceName, path)
		}
		delete(wantLengths, sourceName)
	}
	if len(wantLengths) != 0 {
		t.Fatalf("missing source anchors: %v", wantLengths)
	}
}

func dataflowSummary(t *testing.T, graph graph_store.Store) []string {
	t.Helper()
	var result []string
	for _, edge := range graphtestutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || (edge.Kind != basetypes.EdgeValueFlow && edge.Kind != basetypes.EdgeArgOf && edge.Kind != basetypes.EdgeReturnsTo) {
			continue
		}
		result = append(result, fmt.Sprintf("%s:%s->%s", edge.Kind, basetypes.ToNodeFromID(edge.From).SymbolName(), basetypes.ToNodeFromID(edge.To).SymbolName()))
	}
	return result
}
