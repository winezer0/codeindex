package indexer_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	toolscontract "github.com/winezer0/codeindex/tools/contract"
	querytools "github.com/winezer0/codeindex/tools/query"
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
	result, err := service.FindSourceToSinkCandidates(context.Background(), toolscontract.SourceSinkCandidatesRequest{
		SourcePatterns: []string{"Query"}, SinkPatterns: []string{"Open"},
		Language: "go", MaxDepth: 4, Limit: 4, ScanBudget: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candidates) != 1 || len(result.Candidates[0].Paths) != 1 {
		t.Fatalf("candidates = %+v dataflow = %v", result.Candidates, dataflowSummary(t, graph))
	}
	path := result.Candidates[0].Paths[0]
	if len(path.IDs) != 2 || len(path.Edges) != 1 {
		t.Fatalf("path = %+v", path)
	}
}

func dataflowSummary(t *testing.T, graph graph_store.Store) []string {
	t.Helper()
	var result []string
	for _, edge := range graph_testutil.AllEdges(t, context.Background(), graph) {
		if edge == nil || (edge.Kind != basetypes.EdgeValueFlow && edge.Kind != basetypes.EdgeArgOf && edge.Kind != basetypes.EdgeReturnsTo) {
			continue
		}
		result = append(result, fmt.Sprintf("%s:%s->%s", edge.Kind, basetypes.ParseToNode(edge.From).SymbolName(), basetypes.ParseToNode(edge.To).SymbolName()))
	}
	return result
}
