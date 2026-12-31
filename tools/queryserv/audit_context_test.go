package queryserv

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestAuditNavigationQueries(t *testing.T) {
	svc := newTestService(t)
	tests := []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "audit context aggregates graph evidence",
			run: func(t *testing.T) {
				result, err := svc.GetAuditContext(context.Background(), toolscontract.AuditContextRequest{Symbol: "Handle", MaxDepth: 2, Limit: 5, ScanBudget: 90, IncludeDataflow: true})
				if err != nil {
					t.Fatalf("GetAuditContext: %v", err)
				}
				if result.Anchor == nil || result.Anchor.ID != "main.go::Handle" || result.SymbolContext == nil || result.Callees == nil || result.Impact == nil {
					t.Fatalf("context = %+v, want aggregate evidence", result)
				}
			},
		},
		{
			name: "reachable sinks matches caller pattern",
			run: func(t *testing.T) {
				result, err := svc.FindReachableSinks(context.Background(), toolscontract.ReachableSinksRequest{Entry: "Handle", SinkPatterns: []string{"*Command"}, MaxDepth: 3, Limit: 3, ScanBudget: 90})
				if err != nil {
					t.Fatalf("FindReachableSinks: %v", err)
				}
				if len(result.Sinks) != 2 || result.Sinks[1].ID != "std::os/exec::Command" || len(result.Paths) != 2 {
					t.Fatalf("reachable sinks = %+v", result)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, test.run)
	}
}

func TestSearchResolutionAndPreparationState(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Handle", Limit: 5})
	if err != nil {
		t.Fatalf("SearchSymbols: %v", err)
	}
	if len(hits) != 1 || hits[0].ResolutionState != "exact" || !hits[0].Recommended || hits[0].CandidateCount != 1 {
		t.Fatalf("hits = %+v, want exact recommended resolution", hits)
	}
	status, err := svc.CodeindexStatus(context.Background())
	if err != nil {
		t.Fatalf("CodeindexStatus: %v", err)
	}
	if status.Preparation.State != "ready" || status.Preparation.Freshness != "unknown" || status.Preparation.RepoCount != 0 {
		t.Fatalf("preparation = %+v, want queryable graph with unknown freshness", status.Preparation)
	}
}
func TestAuditNavigationHonorsSharedBudgetAndExactPatterns(t *testing.T) {
	svc := newTestService(t)
	auditResult, err := svc.GetAuditContext(context.Background(), toolscontract.AuditContextRequest{Symbol: "Handle", ScanBudget: 1})
	if err != nil {
		t.Fatalf("GetAuditContext: %v", err)
	}
	if !auditResult.Truncated || auditResult.Callees == nil || len(auditResult.Uncertainties) != 1 {
		t.Fatalf("context = %+v, want shared-budget truncation after canonical call queries", auditResult)
	}
}

// TestGetAuditContextExpandsActiveCandidatesByDefault verifies audit-oriented candidate recall.
func TestGetAuditContextExpandsActiveCandidatesByDefault(t *testing.T) {
	ctx := context.Background()
	unknown := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false})
	graph := graph_memory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, Name: "root"},
		{ID: "candidate", Kind: basetypes.KindFunction, Name: "Run"},
	}, []*basetypes.Edge{{
		From: "root", To: unknown.ID, UnresolvedTarget: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{
			basetypes.MetaCandidateStatus: basetypes.CandidateStatusActive,
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
				CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchMethodNameArity, Reason: "test"}},
			}},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.GetAuditContext(ctx, toolscontract.AuditContextRequest{Symbol: "root", MaxDepth: 1, Limit: 5, ScanBudget: 90})
	if err != nil {
		t.Fatalf("GetAuditContext: %v", err)
	}
	if result.Callees == nil || len(result.Callees.Nodes) != 1 || result.Callees.Nodes[0].ID != "candidate" {
		t.Fatalf("callees = %+v, want the dynamic candidate", result.Callees)
	}
}
