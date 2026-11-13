package queryserv

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graphquery"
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
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID("main.go::Handle")},
				TargetIDs: []string{parityID("std::os/exec::Command")},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
					MaxDepth:   3,
					Limit:      3,
					ScanBudget: 20,
				},
			})
		}},
		{name: "call path scan truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID("main.go::Handle")},
				TargetIDs: []string{parityID("std::os/exec::Command")},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
					ScanBudget: 1,
				},
			})
		}},
		{name: "call path gap evidence", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID("main.go::Handle")},
				TargetIDs: []string{parityID("std::os/exec::Command")},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
					IncludeEvidenceEdges: true,
					MaxDepth:             3,
					Limit:                3,
					ScanBudget:           20,
				},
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
				TargetIDs: []string{parityID(testRunParamID)},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData,
					MaxDepth:   4,
					Limit:      4,
					ScanBudget: 20,
				},
			})
		}},
		{name: "taint target argument slot", query: func(service *Service) (any, error) {
			targetID := parityID(testRunParamID)
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{targetID},
				FlowQueryOptions: toolscontract.FlowQueryOptions{TargetArgIndexes: map[string][]int{targetID: {3}},
					Profile:    basetypes.FlowTaint,
					MaxDepth:   4,
					Limit:      4,
					ScanBudget: 20,
				},
			})
		}},
		{name: "dataflow depth truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData,
					MaxDepth:   1,
					Limit:      4,
					ScanBudget: 20,
				},
			})
		}},
		{name: "dataflow limit truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData,
					MaxDepth:   4,
					Limit:      1,
					ScanBudget: 20,
				},
			})
		}},
		{name: "dataflow scan truncation", query: func(service *Service) (any, error) {
			return service.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
				SourceIDs: []string{parityID(testHandleParamID)},
				TargetIDs: []string{parityID(testRunParamID)},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData,
					ScanBudget: 1,
				},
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
			memoryResult = normalizeParityRevision(t, memoryResult)
			sqliteResult = normalizeParityRevision(t, sqliteResult)
			if !reflect.DeepEqual(memoryResult, sqliteResult) {
				t.Fatalf("results differ:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
			}
		})
	}
}

func TestMemorySQLiteStructuredTaintEvidenceParity(t *testing.T) {
	nodes := []*basetypes.Node{
		node("source-api", basetypes.KindFunction, "Source", "source.go", 1),
		node("source-value", basetypes.KindLocal, "value", "source.go", 2),
		node("sink-api", basetypes.KindFunction, "Sink", "sink.go", 3),
	}
	edges := []*basetypes.Edge{
		{From: "source-api", To: "source-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "source.go", Line: 2, SourceCol: 4, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler"}},
		{From: "source-value", To: "sink-api", Kind: basetypes.EdgeArgOf, SourceFile: "sink.go", Line: 3, SourceCol: 6, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: "handler"}},
	}
	for _, edge := range edges {
		basetypes.EnsureCallSiteIdentity(edge)
	}
	applyQuerySQLiteScope(t, nodes, edges)
	sourceID, sinkID := nodes[0].ID, nodes[2].ID
	memoryStore := graph_memory.New()
	memoryStore.AddBatchContext(context.Background(), nodes, edges)
	sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "structured-taint.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqliteStore.Close() })
	registerQuerySQLiteContract(t, sqliteStore)
	sqliteStore.AddBatchContext(context.Background(), nodes, edges)
	memoryService, err := NewService(memoryStore)
	if err != nil {
		t.Fatal(err)
	}
	sqliteService, err := NewService(sqliteStore)
	if err != nil {
		t.Fatal(err)
	}
	request := toolscontract.FlowPathRequest{
		SourceIDs: []string{sourceID},
		TargetIDs: []string{sinkID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{sourceID: {0}},
			TargetArgIndexes:    map[string][]int{sinkID: {3}},
			MaxDepth:            3,
			Limit:               2,
			ScanBudget:          20,
		},
	}
	memoryResult, err := memoryService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	sqliteResult, err := sqliteService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	memoryResult = normalizeParityRevision(t, memoryResult).(toolscontract.FlowPathResult)
	sqliteResult = normalizeParityRevision(t, sqliteResult).(toolscontract.FlowPathResult)
	if !reflect.DeepEqual(memoryResult, sqliteResult) {
		t.Fatalf("structured taint differs:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
	}
	if len(memoryResult.Paths) != 1 || memoryResult.Paths[0].Classification != toolscontract.FlowPathCandidate {
		t.Fatalf("structured taint result=%+v", memoryResult)
	}
	// Slots alone cannot replace the deliberately absent actual Calls evidence.
	if len(memoryResult.Gaps) != 2 || memoryResult.Gaps[0].Code != graphquery.GapCallSiteMissing || memoryResult.Gaps[1].Code != graphquery.GapCallSiteMissing {
		t.Fatalf("missing-call diagnostics = %+v", memoryResult.Gaps)
	}
	for _, edge := range memoryResult.Paths[0].Edges {
		if edge.CallSiteID == "" || edge.OccurrenceID == "" {
			t.Fatalf("binding evidence missing from edge: %+v", edge)
		}
		if edge.CallerCallable != "handler" {
			t.Fatalf("caller callable missing after storage round-trip: %+v", edge)
		}
	}
	request.TargetArgIndexes[sinkID] = []int{1}
	memoryConflict, err := memoryService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	sqliteConflict, err := sqliteService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	memoryConflict = normalizeParityRevision(t, memoryConflict).(toolscontract.FlowPathResult)
	sqliteConflict = normalizeParityRevision(t, sqliteConflict).(toolscontract.FlowPathResult)
	if !reflect.DeepEqual(memoryConflict, sqliteConflict) {
		t.Fatalf("slot conflict differs:\nmemory=%+v\nsqlite=%+v", memoryConflict, sqliteConflict)
	}
	if len(memoryConflict.Paths) != 0 || flowResultHasGap(memoryConflict, "slot_conflict") {
		t.Fatalf("known slot mismatch should exclude the path without a gap: %+v", memoryConflict)
	}
}

func TestMemorySQLiteBoundAccessEvidenceParity(t *testing.T) {
	nodes := []*basetypes.Node{
		node("access-source", basetypes.KindFunction, "Source", "source.go", 1),
		node("access-value", basetypes.KindLocal, "value", "source.go", 2),
		node("access-field", basetypes.KindField, "host", "source.go", 2),
		node("access-sink", basetypes.KindFunction, "Sink", "sink.go", 3),
	}
	callSite := "handler:access:1"
	edges := []*basetypes.Edge{
		{From: "access-source", To: "access-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "source.go", Line: 2, SourceCol: 4, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: callSite}},
		{From: "access-value", To: "access-field", Kind: basetypes.EdgeWrites, SourceFile: "source.go", Line: 2, SourceCol: 8, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaMemoryLocation: "heap:object-1", basetypes.MetaCallerCallable: "handler", basetypes.MetaFieldPath: "host", basetypes.MetaCallSiteID: callSite}},
		{From: "access-field", To: "access-sink", Kind: basetypes.EdgeArgOf, SourceFile: "sink.go", Line: 3, SourceCol: 6, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: "handler", basetypes.MetaCallSiteID: callSite}},
	}
	for _, edge := range edges {
		basetypes.EnsureCallSiteIdentity(edge)
	}
	applyQuerySQLiteScope(t, nodes, edges)
	memoryStore := graph_memory.New()
	memoryStore.AddBatchContext(context.Background(), nodes, edges)
	sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "bound-access.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqliteStore.Close() })
	registerQuerySQLiteContract(t, sqliteStore)
	sqliteStore.AddBatchContext(context.Background(), nodes, edges)
	memoryService, err := NewService(memoryStore)
	if err != nil {
		t.Fatal(err)
	}
	sqliteService, err := NewService(sqliteStore)
	if err != nil {
		t.Fatal(err)
	}
	request := toolscontract.FlowPathRequest{
		SourceIDs: []string{nodes[0].ID},
		TargetIDs: []string{nodes[3].ID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{nodes[0].ID: {0}},
			TargetArgIndexes:    map[string][]int{nodes[3].ID: {3}},
			MaxDepth:            4,
			Limit:               4,
			ScanBudget:          20,
		},
	}
	memoryResult, err := memoryService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	sqliteResult, err := sqliteService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	memoryResult = normalizeParityRevision(t, memoryResult).(toolscontract.FlowPathResult)
	sqliteResult = normalizeParityRevision(t, sqliteResult).(toolscontract.FlowPathResult)
	if !reflect.DeepEqual(memoryResult, sqliteResult) {
		t.Fatalf("bound access differs:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
	}
	if len(memoryResult.Paths) != 0 || !flowResultHasGap(memoryResult, analysiscontract.GapAccessValueFlowUnproven) {
		t.Fatalf("bound access result=%+v", memoryResult)
	}

	edges[1].Meta[basetypes.MetaMemoryLocation] = ""
	request.SourceReturnIndexes = map[string][]int{nodes[0].ID: {0}}
	// Rebuild both stores with the unbound access fact; it must become a gap,
	// not a verified path, in both backends.
	memoryStore = graph_memory.New()
	memoryStore.AddBatchContext(context.Background(), nodes, edges)
	unboundSQLite, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "unbound-access.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unboundSQLite.Close() })
	registerQuerySQLiteContract(t, unboundSQLite)
	unboundSQLite.AddBatchContext(context.Background(), nodes, edges)
	memoryService, _ = NewService(memoryStore)
	sqliteService, _ = NewService(unboundSQLite)
	memoryResult, err = memoryService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	sqliteResult, err = sqliteService.QueryFlowPaths(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	memoryResult = normalizeParityRevision(t, memoryResult).(toolscontract.FlowPathResult)
	sqliteResult = normalizeParityRevision(t, sqliteResult).(toolscontract.FlowPathResult)
	if !reflect.DeepEqual(memoryResult, sqliteResult) {
		t.Fatalf("unbound access differs:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
	}
	if len(memoryResult.Paths) != 0 || !flowResultHasGap(memoryResult, analysiscontract.GapAccessValueFlowUnproven) {
		t.Fatalf("unbound access result=%+v", memoryResult)
	}
}

func TestMemorySQLiteCandidateValueFlowParity(t *testing.T) {
	nodes := []*basetypes.Node{
		node("candidate-source", basetypes.KindFunction, "Source", "source.go", 1),
		node("candidate-value", basetypes.KindLocal, "value", "source.go", 2),
		node("candidate-sink", basetypes.KindFunction, "Sink", "sink.go", 3),
	}
	edges := []*basetypes.Edge{
		{From: "candidate-source", To: "candidate-value", Kind: basetypes.EdgeReturnsTo, SourceFile: "source.go", Line: 2, SourceCol: 4, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaCallerCallable: "handler"}},
		{From: "candidate-value", To: "candidate-sink", Kind: basetypes.EdgeArgOf, SourceFile: "sink.go", Line: 3, SourceCol: 6, Meta: map[string]any{basetypes.MetaArgIndex: 3, basetypes.MetaCallerCallable: "handler", basetypes.MetaCandidate: true}},
	}
	for _, edge := range edges {
		basetypes.EnsureCallSiteIdentity(edge)
	}
	applyQuerySQLiteScope(t, nodes, edges)
	memoryStore := graph_memory.New()
	if err := memoryStore.AddBatchContext(context.Background(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "candidate.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqliteStore.Close() })
	registerQuerySQLiteContract(t, sqliteStore)
	if err := sqliteStore.AddBatchContext(context.Background(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	memory, err := NewService(memoryStore)
	if err != nil {
		t.Fatal(err)
	}
	sqlite, err := NewService(sqliteStore)
	if err != nil {
		t.Fatal(err)
	}
	req := toolscontract.FlowPathRequest{
		SourceIDs: []string{nodes[0].ID},
		TargetIDs: []string{nodes[2].ID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			SourceReturnIndexes: map[string][]int{nodes[0].ID: {0}},
			TargetArgIndexes:    map[string][]int{nodes[2].ID: {3}},
			MaxDepth:            4,
			Limit:               4,
			ScanBudget:          20,
		},
	}
	mr, err := memory.QueryFlowPaths(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	sr, err := sqlite.QueryFlowPaths(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	mr = normalizeParityRevision(t, mr).(toolscontract.FlowPathResult)
	sr = normalizeParityRevision(t, sr).(toolscontract.FlowPathResult)
	if !reflect.DeepEqual(mr, sr) || len(mr.Paths) != 1 || mr.Paths[0].Classification != toolscontract.FlowPathCandidate {
		t.Fatalf("candidate evidence differs: memory=%+v sqlite=%+v", mr, sr)
	}
}

func TestMemorySQLiteBoundReadEvidenceParity(t *testing.T) {
	makeNodes := func() []*basetypes.Node {
		return []*basetypes.Node{
			node("read-source", basetypes.KindFunction, "Source", "source.go", 1),
			node("read-value", basetypes.KindLocal, "value", "source.go", 2),
			node("read-owner", basetypes.KindFunction, "Owner", "owner.go", 3),
		}
	}
	makeEdges := func(bound bool) []*basetypes.Edge {
		meta := map[string]any{basetypes.MetaCallerCallable: "handler", basetypes.MetaMemoryLocation: "heap:object-2"}
		if bound {
			meta[basetypes.MetaFieldPath] = "host"
		} else {
			meta[basetypes.MetaFieldPath] = ""
		}
		return []*basetypes.Edge{
			{From: "read-source", To: "read-value", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTInferred},
			{From: "read-owner", To: "read-value", Kind: basetypes.EdgeReads, Origin: basetypes.OriginASTInferred, Meta: meta},
		}
	}
	query := func(t *testing.T, bound bool) toolscontract.FlowPathResult {
		t.Helper()
		nodes := makeNodes()
		edges := makeEdges(bound)
		applyQuerySQLiteScope(t, nodes, edges)
		memoryStore := graph_memory.New()
		memoryStore.AddBatchContext(context.Background(), nodes, edges)
		sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "read-parity.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sqliteStore.Close() })
		registerQuerySQLiteContract(t, sqliteStore)
		sqliteStore.AddBatchContext(context.Background(), nodes, edges)
		memoryService, _ := NewService(memoryStore)
		sqliteService, _ := NewService(sqliteStore)
		request := toolscontract.FlowPathRequest{
			SourceIDs: []string{nodes[0].ID},
			TargetIDs: []string{nodes[2].ID},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
				MaxDepth:   3,
				Limit:      2,
				ScanBudget: 20,
			},
		}
		memoryResult, err := memoryService.QueryFlowPaths(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		sqliteResult, err := sqliteService.QueryFlowPaths(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		memoryResult = normalizeParityRevision(t, memoryResult).(toolscontract.FlowPathResult)
		sqliteResult = normalizeParityRevision(t, sqliteResult).(toolscontract.FlowPathResult)
		if !reflect.DeepEqual(memoryResult, sqliteResult) {
			t.Fatalf("read parity differs:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
		}
		return memoryResult
	}
	bound := query(t, true)
	if len(bound.Paths) != 0 || !flowResultHasGap(bound, analysiscontract.GapAccessValueFlowUnproven) {
		t.Fatalf("bound read result=%+v", bound)
	}
	unbound := query(t, false)
	if len(unbound.Paths) != 0 || !flowResultHasGap(unbound, "missing_field_binding") {
		t.Fatalf("unbound read result=%+v", unbound)
	}
}

func TestMemorySQLiteBoundContainerReadEvidenceParity(t *testing.T) {
	makeNodes := func() []*basetypes.Node {
		return []*basetypes.Node{
			node("container-source", basetypes.KindFunction, "Source", "source.go", 1),
			node("container-value", basetypes.KindLocal, "value", "source.go", 2),
			node("container-owner", basetypes.KindFunction, "Owner", "owner.go", 3),
		}
	}
	query := func(t *testing.T, bound bool) toolscontract.FlowPathResult {
		nodes := makeNodes()
		key := ""
		if bound {
			key = "host"
		}
		edges := []*basetypes.Edge{
			{From: "container-source", To: "container-value", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTInferred},
			{From: "container-owner", To: "container-value", Kind: basetypes.EdgeReads, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaCallerCallable: "handler", basetypes.MetaMemoryLocation: "heap:object-3", basetypes.MetaContainerKey: key}},
		}
		applyQuerySQLiteScope(t, nodes, edges)
		memoryStore := graph_memory.New()
		memoryStore.AddBatchContext(context.Background(), nodes, edges)
		sqliteStore, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "container-read-parity.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sqliteStore.Close() })
		registerQuerySQLiteContract(t, sqliteStore)
		sqliteStore.AddBatchContext(context.Background(), nodes, edges)
		memoryService, _ := NewService(memoryStore)
		sqliteService, _ := NewService(sqliteStore)
		request := toolscontract.FlowPathRequest{
			SourceIDs: []string{nodes[0].ID},
			TargetIDs: []string{nodes[2].ID},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
				MaxDepth:   3,
				Limit:      2,
				ScanBudget: 20,
			},
		}
		memoryResult, err := memoryService.QueryFlowPaths(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		sqliteResult, err := sqliteService.QueryFlowPaths(context.Background(), request)
		if err != nil {
			t.Fatal(err)
		}
		memoryResult = normalizeParityRevision(t, memoryResult).(toolscontract.FlowPathResult)
		sqliteResult = normalizeParityRevision(t, sqliteResult).(toolscontract.FlowPathResult)
		if !reflect.DeepEqual(memoryResult, sqliteResult) {
			t.Fatalf("container parity differs:\nmemory=%+v\nsqlite=%+v", memoryResult, sqliteResult)
		}
		return memoryResult
	}
	if result := query(t, true); len(result.Paths) != 0 || !flowResultHasGap(result, analysiscontract.GapAccessValueFlowUnproven) {
		t.Fatalf("bound container result=%+v", result)
	}
	if result := query(t, false); len(result.Paths) != 0 || !flowResultHasGap(result, "missing_container_binding") {
		t.Fatalf("unbound container result=%+v", result)
	}
}

func flowResultHasGap(result toolscontract.FlowPathResult, code string) bool {
	for _, gap := range result.Gaps {
		if gap.Code == code {
			return true
		}
	}
	return false
}

// normalizeParityRevision removes only backend-local ownership and mutation counters.
func normalizeParityRevision(t *testing.T, result any) any {
	t.Helper()
	if flow, ok := result.(toolscontract.FlowPathResult); ok {
		baseIdentity := flow.AnalysisRevision.CacheKey()
		_, suffix, namespaced := strings.Cut(flow.SnapshotIdentity, ":")
		if !namespaced || !strings.HasPrefix(suffix, baseIdentity) {
			t.Fatalf("snapshot identity %q is not bound to analysis revision %q", flow.SnapshotIdentity, baseIdentity)
		}
		overlaySuffix := strings.TrimPrefix(suffix, baseIdentity)
		if overlaySuffix != "" && !strings.HasPrefix(overlaySuffix, ":") {
			t.Fatalf("invalid snapshot suffix %q", overlaySuffix)
		}
		flow.AnalysisRevision.ProjectionRevision = 0
		flow.SnapshotIdentity = flow.AnalysisRevision.CacheKey() + overlaySuffix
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
	edges[len(edges)-1].Meta = map[string]any{basetypes.MetaArgIndex: 3}
	edges[len(edges)-1].Vias = []string{basetypes.ViaGRPCStub}
	return append(edges, &basetypes.Edge{
		From: testHandleParamID, To: testRunParamID,
		Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 6,
		Origin: basetypes.OriginASTInferred, Vias: []string{basetypes.ViaGRPCStub},
	})
}
