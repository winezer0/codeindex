package queryserv

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type parityServices struct {
	memory *Service
	sqlite *Service
}

func TestMemorySQLiteQueryParity(t *testing.T) {
	services := newParityServices(t)
	tests := []struct {
		name  string
		query func(*Service) (any, error)
	}{
		{name: "callees", query: func(service *Service) (any, error) {
			return service.FindCallees(context.Background(), toolscontract.CallQueryRequest{Symbol: parityID("main.go::Handle"), Depth: 2, Limit: 5, ScanBudget: 20})
		}},
		{name: "partial symbol search fallback", query: func(service *Service) (any, error) {
			return service.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Hand", Limit: 5})
		}},
		{name: "callers", query: func(service *Service) (any, error) {
			return service.FindCallers(context.Background(), toolscontract.CallQueryRequest{Symbol: parityID("std::os/exec::Command"), Depth: 2, Limit: 5, ScanBudget: 20})
		}},
		{name: "call path", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{SourceIDs: []string{parityID("main.go::Handle")}, TargetIDs: []string{parityID("std::os/exec::Command")}, Profile: basetypes.FlowCall, MaxDepth: 3, Limit: 3, ScanBudget: 20})
		}},
		{name: "call path scan truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{SourceIDs: []string{parityID("main.go::Handle")}, TargetIDs: []string{parityID("std::os/exec::Command")}, Profile: basetypes.FlowCall, ScanBudget: 1})
		}},
		{name: "call path gap evidence", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID("main.go::Handle")}, TargetIDs: []string{parityID("std::os/exec::Command")}, Profile: basetypes.FlowCall, IncludeEvidenceEdges: true,
				MaxDepth: 3, Limit: 3, ScanBudget: 20,
			})
		}},
		{name: "callees limit truncation", query: func(service *Service) (any, error) {
			return service.FindCallees(context.Background(), toolscontract.CallQueryRequest{Symbol: parityID("main.go::Handle"), Depth: 3, Limit: 1, ScanBudget: 20})
		}},
		{name: "callees depth truncation", query: func(service *Service) (any, error) {
			return service.FindCallees(context.Background(), toolscontract.CallQueryRequest{Symbol: parityID("main.go::Handle"), Depth: 1, Limit: 5, ScanBudget: 20})
		}},
		{name: "file summary", query: func(service *Service) (any, error) {
			return service.GetFileSummary(context.Background(), toolscontract.FileSummaryRequest{FilePath: "main.go", Limit: 20, ScanBudget: 100})
		}},
		{name: "file summary scan truncation", query: func(service *Service) (any, error) {
			return service.GetFileSummary(context.Background(), toolscontract.FileSummaryRequest{FilePath: "main.go", Limit: 20, ScanBudget: 3})
		}},
		{name: "dataflow paths", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)}, Profile: basetypes.FlowData, MaxDepth: 4, Limit: 4, ScanBudget: 20,
			})
		}},
		{name: "dataflow depth truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)}, Profile: basetypes.FlowData, MaxDepth: 1, Limit: 4, ScanBudget: 20,
			})
		}},
		{name: "dataflow limit truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)}, Profile: basetypes.FlowData, MaxDepth: 4, Limit: 1, ScanBudget: 20,
			})
		}},
		{name: "dataflow scan truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)}, Profile: basetypes.FlowData, ScanBudget: 1,
			})
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			memoryResult, memoryErr := test.query(services.memory)
			sqliteResult, sqliteErr := test.query(services.sqlite)
			if !reflect.DeepEqual(memoryErr, sqliteErr) {
				t.Fatalf("errors differ: memory=%v sqlite=%v", memoryErr, sqliteErr)
			}
			memoryResult = normalizeParityRevision(memoryResult)
			sqliteResult = normalizeParityRevision(sqliteResult)
			if !reflect.DeepEqual(memoryResult, sqliteResult) {
				t.Fatalf("results differ:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
			}
		})
	}
}

func normalizeParityRevision(result any) any {
	if flow, ok := result.(toolscontract.FlowPathResult); ok {
		flow.AnalysisRevision.ProjectionRevision = 0
		return flow
	}
	return result
}

func boolPointer(value bool) *bool {
	return &value
}
func parityID(id string) string {
	for _, node := range testNodes() {
		if node.ID != id {
			continue
		}
		node.WorkspaceID = "workspace-query"
		node.RepoPrefix = "repo-query"
		node.ProjectID = "."
		scopeID, err := scope.BuildScopeID(node.WorkspaceID, node.RepoPrefix, node.ProjectID)
		if err != nil {
			panic(err)
		}
		node.ScopeID = scopeID
		return node.InitNodeID()
	}
	return id
}
func newParityServices(t *testing.T) parityServices {
	t.Helper()
	nodes := parityNodes()
	edges := parityEdges()
	applyQuerySQLiteScope(t, nodes, edges)
	memoryStore := graph_memory.New()
	memoryStore.AddBatchContext(context.Background(), nodes, edges)
	sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "parity.sqlite"))
	if err != nil {
		t.Fatalf("Open SQLite: %v", err)
	}
	t.Cleanup(func() { _ = sqliteStore.Close() })
	registerQuerySQLiteContract(t, sqliteStore)
	sqliteStore.AddBatchContext(context.Background(), nodes, edges)
	memoryService, err := NewService(memoryStore)
	if err != nil {
		t.Fatalf("NewService memory: %v", err)
	}
	sqliteService, err := NewService(sqliteStore)
	if err != nil {
		t.Fatalf("NewService SQLite: %v", err)
	}
	return parityServices{memory: memoryService, sqlite: sqliteService}
}
func parityNodes() []*basetypes.Node {
	return testNodes()
}
func parityEdges() []*basetypes.Edge {
	edges := testEdges()
	edges[len(edges)-1].Vias = []string{basetypes.ViaGRPCStub}
	return append(edges, &basetypes.Edge{
		From: testHandleParamID, To: testRunParamID,
		Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 6,
		Origin: basetypes.OriginASTInferred, Vias: []string{basetypes.ViaGRPCStub},
	})
}
