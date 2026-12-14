package queryserv

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type countingNodeQueryGraph struct {
	*graph_memory.Graph
	queryNodeCalls int
}

func (graph *countingNodeQueryGraph) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	graph.queryNodeCalls++
	return graph.Graph.QueryNodesContext(ctx, query)
}

func TestGetSymbolContextByIDSkipsAmbiguityEnumeration(t *testing.T) {
	ctx := context.Background()
	graph := &countingNodeQueryGraph{Graph: graph_memory.New()}
	if err := graph.AddBatchContext(ctx, testNodes(), testEdges()); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	result, err := service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{ID: "main.go::Handle"})
	if err != nil {
		t.Fatalf("GetSymbolContext by ID: %v", err)
	}
	if result.Node.ID != "main.go::Handle" {
		t.Fatalf("node ID = %q, want main.go::Handle", result.Node.ID)
	}
	if graph.queryNodeCalls != 0 {
		t.Fatalf("ID lookup enumerated graph nodes %d times, want 0", graph.queryNodeCalls)
	}
}

func TestGetSymbolContextByIDRespectsScopeWithoutCandidateSearch(t *testing.T) {
	ctx := context.Background()
	graph := &countingNodeQueryGraph{Graph: graph_memory.New()}
	if err := graph.AddBatchContext(ctx, testNodes(), testEdges()); err != nil {
		t.Fatalf("AddBatchContext: %v", err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}

	_, err = service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{ID: "main.go::Handle", ScopeID: "another-scope"})
	if err != toolscontract.ErrNodeNotFound {
		t.Fatalf("GetSymbolContext out-of-scope ID error = %v, want ErrNodeNotFound", err)
	}
	_, err = service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{ID: "missing::Handle"})
	if err != toolscontract.ErrNodeNotFound {
		t.Fatalf("GetSymbolContext missing ID error = %v, want ErrNodeNotFound", err)
	}
	if graph.queryNodeCalls != 0 {
		t.Fatalf("ID lookup enumerated graph nodes %d times, want 0", graph.queryNodeCalls)
	}
}
