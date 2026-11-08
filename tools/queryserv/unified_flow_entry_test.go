package queryserv

import (
	"context"
	"testing"

	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestCallNeighborhoodAndPairPathShareCallEvidence(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()
	callees, err := service.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 3, Limit: 10, ScanBudget: 100})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := service.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"main.go::Handle"},
		TargetIDs: []string{"std::os/exec::Command"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth:   3,
			Limit:      10,
			ScanBudget: 100,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths.Paths) != 1 {
		t.Fatalf("pair paths = %+v", paths.Paths)
	}
	neighborhoodEdges := make(map[string]struct{}, len(callees.Edges))
	for _, edge := range callees.Edges {
		neighborhoodEdges[edge.From+"\x00"+edge.To+"\x00"+string(edge.Kind)] = struct{}{}
	}
	for _, edge := range paths.Paths[0].Edges {
		key := edge.From + "\x00" + edge.To + "\x00" + string(edge.Kind)
		if _, ok := neighborhoodEdges[key]; !ok {
			t.Fatalf("pair edge %q missing from callee neighborhood: %+v", key, callees.Edges)
		}
	}
}
