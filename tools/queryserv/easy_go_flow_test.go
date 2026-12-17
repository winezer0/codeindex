package queryserv_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/internal/testfixture"
	queryserv "github.com/winezer0/codeindex/tools/queryserv"
	contract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
)

type easyGoStore struct {
	writer graph_store.ContextGraphWriter
	reader graph_store.ContextReader
	close  func() error
}

func TestEasyGoRouteToCommandParity(t *testing.T) {
	root, err := testfixture.Path("easy/go")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		store func(*testing.T) easyGoStore
	}{
		{name: "memory", store: func(*testing.T) easyGoStore {
			graph := graph_memory.New()
			return easyGoStore{writer: graph, reader: graph, close: func() error { return nil }}
		}},
		{name: "sqlite", store: func(t *testing.T) easyGoStore {
			graph, openErr := graph_sqlite.Open(filepath.Join(t.TempDir(), "easy-go.sqlite"))
			if openErr != nil {
				t.Fatal(openErr)
			}
			return easyGoStore{writer: graph, reader: graph, close: graph.Close}
		}},
	}
	var expected []basetypes.EdgeKind
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := test.store(t)
			t.Cleanup(func() { _ = store.close() })
			indexEasyGo(t, root, store.writer)
			kinds := easyGoExecutionKinds(t, store.reader)
			if expected == nil {
				expected = kinds
			} else if !equalEdgeKinds(expected, kinds) {
				t.Fatalf("edge kinds = %v, want backend parity with %v", kinds, expected)
			}
		})
	}
}

func indexEasyGo(t *testing.T, root string, store graph_store.ContextGraphWriter) {
	t.Helper()
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config := indexer.DefaultConfig()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	config.EnableLSP = false
	config.EnableSCIP = false
	config.EnableSemanticPhase = false
	idx, err := indexer.New(store, registry, config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
}

func easyGoExecutionKinds(t *testing.T, store graph_store.ContextReader) []basetypes.EdgeKind {
	t.Helper()
	nodes, err := store.AllNodesContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var sourceID, sinkID string
	var missingExternalQualNames []string
	for _, node := range nodes {
		if node.QualName == "http::ANY::/exec" {
			sourceID = node.ID
		}
		if node.Name == "Command" && node.PkgName == "os/exec" {
			sinkID = node.ID
			if node.SystemLayer != basetypes.SystemLayerStdlib || node.ArgCount == nil || node.ArgCount.Min != 1 || node.ArgCount.Max != nil {
				t.Fatalf("unexpected command declaration: %+v", node)
			}
		}
		if node.DeclarationOrigin == basetypes.DeclarationSynthetic && node.ResolutionState == basetypes.ResolutionExternal &&
			node.PkgName != "" && node.Name != "" && node.QualName == "" {
			missingExternalQualNames = append(missingExternalQualNames, node.ID)
		}
	}
	if len(missingExternalQualNames) != 0 {
		t.Fatalf("external nodes missing qualified names: %v", missingExternalQualNames)
	}
	if sourceID == "" || sinkID == "" {
		t.Fatalf("source=%q sink=%q, want exact easy/go nodes", sourceID, sinkID)
	}
	engine, err := querycompose.NewEngine(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := engine.Traverse.QueryContext(context.Background(), graphquery.QueryRequest{
		Starts: []string{sourceID}, Targets: []string{sinkID}, Direction: querypolicy.DirectionForward,
		Policy: querypolicy.Policy{Profile: basetypes.FlowCall, Budget: querypolicy.Budget{MaxDepth: 8, MaxPaths: 4}},
	})
	if err != nil || len(direct.Paths) == 0 {
		t.Fatalf("QueryContext result=%+v err=%v", direct, err)
	}
	relations, err := engine.Traverse.QueryRelations(context.Background(), graphquery.RelationQueryRequest{
		NodeID: sourceID, Profile: basetypes.FlowCall, Budget: querypolicy.Budget{MaxDepth: 8},
	})
	if err != nil || !relationsReach(relations.Edges, sinkID) {
		t.Fatalf("QueryRelations result=%+v err=%v", relations, err)
	}
	service, err := queryserv.NewService(store)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.QueryFlowPaths(context.Background(), contract.FlowPathRequest{
		SourceIDs: []string{sourceID},
		TargetIDs: []string{sinkID},
		FlowQueryOptions: contract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 8,
			Limit:    4,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) == 0 {
		t.Fatalf("result = %+v, want executable route-to-command path", result)
	}
	kinds := make([]basetypes.EdgeKind, 0, len(result.Paths[0].Edges))
	for _, edge := range result.Paths[0].Edges {
		kinds = append(kinds, edge.Kind)
		if basetypes.IsDataFlowKind(edge.Kind) {
			t.Fatalf("path contains unexpected data-flow edge %q", edge.Kind)
		}
	}
	if kinds[0] != basetypes.EdgeRouteToHandler || kinds[len(kinds)-1] != basetypes.EdgeCalls {
		t.Fatalf("edge kinds = %v, want route_to_handler followed by calls", kinds)
	}
	return kinds
}

func relationsReach(edges []*basetypes.Edge, targetID string) bool {
	for _, edge := range edges {
		if edge != nil && edge.To == targetID {
			return true
		}
	}
	return false
}

func equalEdgeKinds(left, right []basetypes.EdgeKind) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
