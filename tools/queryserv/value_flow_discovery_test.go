package queryserv

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/fullvalueflow"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestValueFlowDiscoveryBackendParity checks readonly public discovery against both canonical stores.
func TestValueFlowDiscoveryBackendParity(t *testing.T) {
	var previous []toolscontract.ValueFlowDiscoveryCandidate
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			var store interface {
				graph_store.ContextReader
				AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
			}
			if backend == "memory" {
				store = graph_memory.New()
			} else {
				db, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "discovery.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				registerQuerySQLiteContract(t, db)
				t.Cleanup(func() {
					if err := db.Close(); err != nil {
						t.Error(err)
					}
				})
				store = db
			}
			nodes := []*basetypes.Node{
				{Name: "endpoint", Kind: basetypes.KindFunction, FilePath: "endpoint.go", Language: "go", PkgName: "sample"},
				{Name: "first", Kind: basetypes.KindFunction, FilePath: "first.go", Language: "go", PkgName: "sample", StartLine: 2, EndLine: 4, StartCol: 3, EndCol: 5, Meta: map[string]any{basetypes.MetaParameterKind: "original"}},
				{Name: "second", Kind: basetypes.KindFunction, FilePath: "second.go", Language: "go", PkgName: "sample"},
			}
			applyQuerySQLiteScope(t, nodes, nil)
			edges := []*basetypes.Edge{{From: nodes[0].ID, To: nodes[1].ID, Kind: basetypes.EdgeCalls}, {From: nodes[0].ID, To: nodes[2].ID, Kind: basetypes.EdgeCalls}}
			if err := store.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := service.CloseSourceOperations(); err != nil {
					t.Error(err)
				}
			})
			request := toolscontract.ValueFlowDiscoveryRequest{EndpointIDs: []string{nodes[0].ID, "missing", nodes[0].ID}}
			got, err := service.DiscoverValueFlowCandidates(t.Context(), request)
			if err != nil || got.SnapshotIdentity == "" || got.AnalysisRevision.CacheKey() == "" || got.Truncation.Truncated || !reflect.DeepEqual(got.MissingEndpointIDs, []string{"missing"}) || len(got.Candidates) != 2 {
				t.Fatalf("discovery=%+v error=%v", got, err)
			}
			wantBudget := toolscontract.ValueFlowDiscoveryBudget{MaxCandidates: 64, MaxDepth: 1, MaxNodes: 256, MaxEdges: 512, MaxFanout: 32}
			if got.Budget != wantBudget {
				t.Fatalf("effective budget=%+v want=%+v", got.Budget, wantBudget)
			}
			if previous == nil {
				previous = got.Candidates
			} else if !reflect.DeepEqual(got.Candidates, previous) {
				t.Fatalf("backend evidence differs: got=%+v want=%+v", got.Candidates, previous)
			}
			for index, candidate := range got.Candidates {
				if candidate.Node.ID != nodes[index+1].ID || !candidate.Ambiguous || candidate.Reason != basetypes.EdgeCalls || candidate.Score <= 0 || len(candidate.Evidence) == 0 {
					t.Fatalf("candidate=%+v", candidate)
				}
			}
			request.ExpectedSnapshotIdentity = got.SnapshotIdentity
			request.Budget.MaxCandidates = 1
			partial, err := service.DiscoverValueFlowCandidates(t.Context(), request)
			if err != nil || len(partial.Candidates) != 1 || !partial.Truncation.Truncated || !reflect.DeepEqual(partial.Truncation.Reasons, []string{"max_candidates"}) {
				t.Fatalf("partial=%+v error=%v", partial, err)
			}
			partial.Candidates[0].Node.Meta[basetypes.MetaParameterKind] = "changed"
			partial.Candidates[0].Evidence[0] = "changed"
			fresh, err := service.DiscoverValueFlowCandidates(t.Context(), request)
			if err != nil || fresh.Candidates[0].Node.Meta[basetypes.MetaParameterKind] != "original" || fresh.Candidates[0].Evidence[0] == "changed" {
				t.Fatalf("shared discovery evidence=%+v error=%v", fresh, err)
			}
		})
	}
}

type discoveryFaultReader struct {
	*graph_memory.Graph
	err error
}

// GetNodesByIDsContext preserves resolver read failures instead of producing an empty discovery result.
func (r discoveryFaultReader) GetNodesByIDsContext(context.Context, []string) (map[string]*basetypes.Node, error) {
	return nil, r.err
}

// TestValueFlowDiscoveryPropagatesBackendFailure prevents failed endpoint lookups from looking complete.
func TestValueFlowDiscoveryPropagatesBackendFailure(t *testing.T) {
	want := errors.New("endpoint batch read failed")
	reader := discoveryFaultReader{Graph: graph_memory.New(), err: want}
	service := &Service{store: reader, persistedStore: reader}
	got, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{EndpointIDs: []string{"endpoint"}})
	if !errors.Is(err, want) || !reflect.DeepEqual(got, toolscontract.ValueFlowDiscoveryResult{}) {
		t.Fatalf("result=%+v error=%v", got, err)
	}
}

// TestValueFlowDiscoveryUsesActiveOverlay checks that preparation suggestions share the query snapshot.
func TestValueFlowDiscoveryUsesActiveOverlay(t *testing.T) {
	store := graph_memory.New()
	if err := store.AddNodeContext(t.Context(), &basetypes.Node{ID: "endpoint", Name: "endpoint", Kind: basetypes.KindFunction}); err != nil {
		t.Fatal(err)
	}
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{{ID: "owner", Name: "owner", Kind: basetypes.KindFunction, FilePath: "owner.go"}}, Edges: []*basetypes.Edge{{From: "endpoint", To: "owner", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}}}
	service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	got, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{EndpointIDs: []string{"endpoint"}})
	if err != nil || len(got.Candidates) != 1 || got.Candidates[0].Node.ID != "owner" || !got.AnalysisRevision.Equal(revision) {
		t.Fatalf("overlay discovery=%+v error=%v", got, err)
	}
	defaults := fullDiscoveryTestBudget()
	if got.Budget != defaults {
		t.Fatalf("overlay budget=%+v want=%+v", got.Budget, defaults)
	}
}

// fullDiscoveryTestBudget verifies the public values against canonical native normalization.
func fullDiscoveryTestBudget() toolscontract.ValueFlowDiscoveryBudget {
	budget := fullvalueflow.NormalizeBudget(querypolicy.Budget{})
	return toolscontract.ValueFlowDiscoveryBudget{MaxCandidates: budget.MaxCandidates, MaxDepth: budget.MaxDepth, MaxNodes: budget.MaxNodes, MaxEdges: budget.MaxEdges, MaxFanout: budget.MaxFanout}
}

// TestValueFlowDiscoveryInvalidRequests preserves strict identity, budget, and backend boundaries.
func TestValueFlowDiscoveryInvalidRequests(t *testing.T) {
	store := graph_memory.New()
	service := &Service{store: store, persistedStore: store}
	for _, budget := range []toolscontract.ValueFlowDiscoveryBudget{{MaxNodes: -1}, {MaxEdges: -1}, {MaxDepth: -1}, {MaxFanout: -1}, {MaxCandidates: -1}, {MaxEdges: toolscontract.MaxValueFlowDiscoveryWork + 1}} {
		if _, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{Budget: budget}); !errors.Is(err, toolscontract.ErrInvalidFlowQuery) {
			t.Fatalf("budget=%+v error=%v", budget, err)
		}
	}
	if _, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{ExpectedSnapshotIdentity: "old"}); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("stale identity=%v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.DiscoverValueFlowCandidates(ctx, toolscontract.ValueFlowDiscoveryRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled query=%v", err)
	}
	service.store = unsupportedCatalogReader{store}
	if _, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{}); err != nil {
		t.Fatalf("strict adjacency reader should not require structured node queries: %v", err)
	}
	service.store = store
	empty, err := service.DiscoverValueFlowCandidates(t.Context(), toolscontract.ValueFlowDiscoveryRequest{})
	if err != nil || !reflect.DeepEqual(empty.Candidates, []toolscontract.ValueFlowDiscoveryCandidate{}) || !reflect.DeepEqual(empty.MissingEndpointIDs, []string{}) {
		t.Fatalf("empty=%+v error=%v", empty, err)
	}
}
