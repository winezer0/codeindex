package flowquery

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querycompose "github.com/winezer0/codeindex/graph/graphquery/compose"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/scope"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestNativeUnresolvedEndpointFiltersUseStoredFacts(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			ctx := t.Context()
			scopeID, err := scope.BuildScopeID("fixture", "repo", ".")
			if err != nil {
				t.Fatal(err)
			}
			var store graph_store.Store = graphmemory.New()
			if backend == "sqlite" {
				database, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "references.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = database.Close() })
				if err := database.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "fixture", RepoPrefix: "repo", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}); err != nil {
					t.Fatal(err)
				}
				store = database
			}
			caller := &basetypes.Node{Name: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "fixture", RepoPrefix: "repo", ProjectID: "."}
			caller.InitNodeID()
			target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "lookup", Language: basetypes.LanguageGo, PkgName: "catalog", ScopeID: scopeID, WorkspaceID: "fixture", RepoPrefix: "repo", ProjectID: "."}
			target.ID = target.NativeNodeID()
			edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
			edge.SetTarget(target)
			if err := store.AddBatchContext(ctx, []*basetypes.Node{caller}, []*basetypes.Edge{edge}); err != nil {
				t.Fatal(err)
			}
			engine, err := querycompose.NewEngine(ctx, store)
			if err != nil {
				t.Fatal(err)
			}
			service, err := New(store, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				options toolscontract.FlowQueryOptions
				want    bool
			}{
				{toolscontract.FlowQueryOptions{ScopeID: scopeID, RepoPrefix: "repo", Package: "catalog", Language: basetypes.LanguageGo, NodeKinds: []basetypes.NodeKind{basetypes.KindMethod}}, true},
				{toolscontract.FlowQueryOptions{RepoPrefix: "another"}, false},
				{toolscontract.FlowQueryOptions{Packages: []string{"another"}}, false},
				{toolscontract.FlowQueryOptions{NodeKinds: []basetypes.NodeKind{basetypes.KindFile}}, false},
			} {
				existing, err := service.ExistingEndpoints(ctx, []string{target.ID}, toolscontract.FlowPathRequest{FlowQueryOptions: tc.options})
				if err != nil || existing[target.ID] != tc.want {
					t.Fatalf("endpoint admission = %v, %v, want %v for %+v", existing, err, tc.want, tc.options)
				}
			}
			traced, err := service.Query(ctx, toolscontract.FlowPathRequest{
				SourceIDs: []string{caller.ID}, TargetIDs: []string{target.ID},
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, ScopeID: scopeID},
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, gap := range traced.Gaps {
				boundary := gap.BoundaryEdge
				if boundary != nil && boundary.To == target.ID && boundary.UnresolvedTarget != nil && boundary.UnresolvedTarget.Name == target.Name {
					return
				}
			}
			t.Fatalf("expected virtual boundary evidence, got %+v", traced.Gaps)
		})
	}
}

// TestDataQueriesExcludeExecutionWithoutSpendingPathBudget checks both native backends.
func TestDataQueriesExcludeExecutionWithoutSpendingPathBudget(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			ctx := context.Background()
			scopeID, err := scope.BuildScopeID("flow-proof", "flow-proof", ".")
			if err != nil {
				t.Fatal(err)
			}
			var store graph_store.Store = graphmemory.New()
			if backend == "sqlite" {
				database, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "flow.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := database.Close(); err != nil {
						t.Error(err)
					}
				})
				if err := database.SetRepoIndexStateContext(ctx, graph_store.RepoIndexState{ScopeID: scopeID, WorkspaceID: "flow-proof", RepoPrefix: "flow-proof", ProjectID: ".", AnalysisContractSnapshot: analysiscontract.ContractSnapshot()}); err != nil {
					t.Fatal(err)
				}
				store = database
			}
			var nodes []*basetypes.Node
			ids := map[string]string{}
			for _, id := range []string{"source", "only", "value", "sink"} {
				node := &basetypes.Node{Name: id, Kind: basetypes.KindFunction, ScopeID: scopeID, WorkspaceID: "flow-proof", RepoPrefix: "flow-proof", ProjectID: "."}
				node.InitNodeID()
				ids[id] = node.ID
				nodes = append(nodes, node)
			}
			if err := store.AddBatchContext(ctx, nodes, []*basetypes.Edge{
				{From: ids["source"], To: ids["sink"], Kind: basetypes.EdgeCalls},
				{From: ids["only"], To: ids["sink"], Kind: basetypes.EdgeCalls},
				{From: ids["only"], To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing", ScopeID: scopeID, Language: "go"}.ToNodeID(), Kind: basetypes.EdgeCalls},
				{From: ids["source"], To: ids["value"], Kind: basetypes.EdgeValueFlow},
				{From: ids["value"], To: ids["sink"], Kind: basetypes.EdgeArgOf},
			}); err != nil {
				t.Fatal(err)
			}
			engine, err := querycompose.NewEngine(ctx, store)
			if err != nil {
				t.Fatal(err)
			}
			service, err := New(store, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
			if err != nil {
				t.Fatal(err)
			}
			for _, profile := range []basetypes.FlowProfile{basetypes.FlowTaint, basetypes.FlowData} {
				t.Run(string(profile), func(t *testing.T) {
					options := toolscontract.FlowQueryOptions{Profile: profile, Limit: 1, MaxDepth: 6}
					result, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{ids["source"]}, TargetIDs: []string{ids["sink"]}, FlowQueryOptions: options})
					if err != nil {
						t.Fatal(err)
					}
					want := []string{ids["source"], ids["value"], ids["sink"]}
					options.TargetOrigins = map[string][]string{ids["sink"]: {ids["only"]}}
					unrelated, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{ids["source"]}, TargetIDs: []string{ids["sink"]}, FlowQueryOptions: options})
					if err != nil || len(unrelated.Paths) != 0 {
						t.Fatalf("unrelated shifted sink: %+v, %v", unrelated, err)
					}
					options.TargetOrigins[ids["sink"]] = []string{ids["source"]}
					anchored, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{ids["source"]}, TargetIDs: []string{ids["sink"]}, FlowQueryOptions: options})
					if err != nil || len(anchored.Paths) != 1 || !slices.Equal(anchored.Paths[0].NodeIDs, want) {
						t.Fatalf("anchored sink: %+v, %v", anchored, err)
					}
					options.TargetOrigins = nil
					if len(result.Paths) != 1 || !slices.Equal(result.Paths[0].NodeIDs, want) || result.Paths[0].Classification != toolscontract.FlowPathCandidate {
						t.Fatalf("data paths = %+v, want %v", result.Paths, want)
					}
					canonical, idErr := toolscontract.EvidencePathID(result.Paths[0])
					if idErr != nil || result.Paths[0].ID != canonical {
						t.Fatalf("flow path ID = %q, canonical = %q, err = %v", result.Paths[0].ID, canonical, idErr)
					}
					if len(result.Pairs) != 1 || !slices.Equal(result.Pairs[0].PathIDs, []string{result.Paths[0].ID}) {
						t.Fatalf("pair references = %+v", result.Pairs)
					}
					for _, source := range []string{"only", "sink"} {
						empty, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{ids[source]}, TargetIDs: []string{ids["sink"]}, FlowQueryOptions: options})
						if err != nil || len(empty.Paths) != 0 || len(empty.PotentialPaths) != 0 || len(empty.Pairs[0].PathIDs) != 0 {
							t.Fatalf("empty data query = %+v, err=%v", empty, err)
						}
						if source == "only" && profile == basetypes.FlowTaint && len(empty.Gaps) == 0 {
							t.Fatal("unresolved execution boundary lost its diagnostics")
						}
						emptyNeighborhood, err := service.QueryFlowNeighborhood(ctx, toolscontract.FlowNeighborhoodRequest{RootIDs: []string{ids[source]}, Direction: toolscontract.FlowDirectionForward, FlowQueryOptions: options})
						if err != nil || len(emptyNeighborhood.Paths) != 0 || len(emptyNeighborhood.Roots) != 1 || emptyNeighborhood.Roots[0].State == toolscontract.FlowRootFound {
							t.Fatalf("empty data neighborhood reported a found path: %+v, err=%v", emptyNeighborhood, err)
						}
					}
					for _, direction := range []toolscontract.FlowDirection{toolscontract.FlowDirectionForward, toolscontract.FlowDirectionReverse} {
						root := "source"
						if direction == toolscontract.FlowDirectionReverse {
							root = "sink"
						}
						neighborhood, err := service.QueryFlowNeighborhood(ctx, toolscontract.FlowNeighborhoodRequest{RootIDs: []string{ids[root]}, Direction: direction, FlowQueryOptions: options})
						if err != nil || len(neighborhood.Paths) != 1 || !slices.Equal(neighborhood.Paths[0].NodeIDs, want) {
							t.Fatalf("%s data neighborhood=%+v, err=%v", direction, neighborhood.Paths, err)
						}
						assertShiftedNeighborhoodOrigins(t, service, toolscontract.FlowNeighborhoodRequest{
							RootIDs: []string{ids[root]}, Direction: direction, FlowQueryOptions: options,
						}, want, ids["only"])
					}
				})
			}
			call, err := service.Query(ctx, toolscontract.FlowPathRequest{SourceIDs: []string{ids["only"]}, TargetIDs: []string{ids["sink"]}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}})
			if err != nil || len(call.Paths) != 1 || call.Paths[0].Classification != toolscontract.FlowPathExecutionOnly {
				t.Fatalf("independent calls=%+v, err=%v", call.Paths, err)
			}
		})
	}
}

// assertShiftedNeighborhoodOrigins checks endpoint constraints in both neighborhood directions.
func assertShiftedNeighborhoodOrigins(t *testing.T, service *Service, request toolscontract.FlowNeighborhoodRequest, want []string, unrelated string) {
	t.Helper()
	sink := want[len(want)-1]
	request.TargetOrigins = map[string][]string{sink: {want[0]}}
	matched, err := service.QueryFlowNeighborhood(t.Context(), request)
	if err != nil || len(matched.Paths) != 1 || !slices.Equal(matched.Paths[0].NodeIDs, want) {
		t.Fatalf("shifted %s neighborhood = %+v, err=%v", request.Direction, matched, err)
	}
	request.TargetOrigins = map[string][]string{sink: {unrelated}}
	rejected, err := service.QueryFlowNeighborhood(t.Context(), request)
	if err != nil || len(rejected.Paths) != 0 {
		t.Fatalf("unrelated shifted %s neighborhood = %+v, err=%v", request.Direction, rejected, err)
	}
}

func TestCanonicalQueriesOwnRevisionAndCancellationValidation(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}}, nil); err != nil {
		t.Fatal(err)
	}
	engine, err := querycompose.NewEngine(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
	if err != nil {
		t.Fatal(err)
	}
	request := toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			ExpectedRevision: "stale",
		},
	}
	if _, err := service.Execute(ctx, request); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("pair revision error = %v", err)
	}
	if _, err := service.QueryNeighborhood(ctx, NeighborhoodRequest{RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward, Flow: request}); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("neighborhood revision error = %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	request.ExpectedRevision = ""
	if _, err := service.Execute(cancelled, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("pair cancellation error = %v", err)
	}
	if _, err := service.QueryNeighborhood(cancelled, NeighborhoodRequest{RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward, Flow: request}); !errors.Is(err, context.Canceled) {
		t.Fatalf("neighborhood cancellation error = %v", err)
	}
}

func TestMergeZeroHopPathsPrioritizesIdentityPath(t *testing.T) {
	paths := []graphquery.Path{{Nodes: []string{"source", "sink"}}}
	got := mergeZeroHopPaths(paths, []string{"same", "source"}, []string{"same", "sink"}, 1)
	if len(got) != 1 || len(got[0].Nodes) != 1 || got[0].Nodes[0] != "same" {
		t.Fatalf("paths = %#v", got)
	}
}

func TestQueryNeighborhoodSharesCanonicalPolicyAndEndpointFiltering(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Language: "go"},
		{ID: "sink", Kind: basetypes.KindFunction, Language: "go"},
	}, []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeCalls}}); err != nil {
		t.Fatal(err)
	}
	engine, err := querycompose.NewEngine(ctx, graph)
	if err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) { return engine.Traverse, nil })
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.QueryNeighborhood(ctx, NeighborhoodRequest{
		RootIDs: []string{"source"}, Direction: querypolicy.DirectionForward,
		Flow: toolscontract.FlowPathRequest{
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
				Languages: []string{"go"},
				MaxDepth:  1,
				Limit:     4,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Existing["source"] || len(result.Query.Paths) != 1 || len(result.Query.Paths[0].Edges) != 1 {
		t.Fatalf("neighborhood result = %#v", result)
	}
	if result.Policy.Profile != basetypes.FlowCall || result.Policy.Budget.MaxDepth != 1 {
		t.Fatalf("effective policy = %#v", result.Policy)
	}
}

func TestPairResultsMarksUnfinishedPairsNotEvaluated(t *testing.T) {
	result := toolscontract.FlowPathResult{
		FlowEvidence: toolscontract.FlowEvidence{Paths: []toolscontract.GraphPath{{NodeIDs: []string{"source-a", "sink"}}},
			Truncated:        true,
			TruncationReason: graphquery.TruncationPathBudget,
		},
	}
	pairs := pairResults([]string{"source-a", "source-b"}, []string{"sink"}, map[string]bool{"source-a": true, "source-b": true, "sink": true}, result)
	if len(pairs) != 2 || pairs[0].State != toolscontract.FlowPairFound || pairs[1].State != toolscontract.FlowPairNotEvaluated {
		t.Fatalf("pairs = %+v", pairs)
	}
}

func TestServiceQueriesSelectedProfile(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction},
		{ID: "middle", Kind: basetypes.KindFunction},
		{ID: "sink", Kind: basetypes.KindParam},
	}, []*basetypes.Edge{
		{From: "source", To: "middle", Kind: basetypes.EdgeCalls},
		{From: "middle", To: "sink", Kind: basetypes.EdgeValueFlow},
	}); err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(ctx context.Context) (graphquery.TraversalQuery, error) {
		engine, buildErr := querycompose.NewEngine(ctx, graph)
		if buildErr != nil {
			return nil, buildErr
		}
		return engine.Traverse, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint,
			MaxDepth: 4,
			Limit:    2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || len(result.Paths[0].Edges) != 2 {
		t.Fatalf("paths = %+v, want one mixed call/data path", result.Paths)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairFound {
		t.Fatalf("pairs = %+v, want found", result.Pairs)
	}
	if result.Profile != basetypes.FlowTaint || result.Budget.MaxDepth != 4 || result.AnalysisRevision.ParserContractRevision == 0 {
		t.Fatalf("metadata = profile:%q budget:%+v revision:%+v", result.Profile, result.Budget, result.AnalysisRevision)
	}
}

func TestServiceReportsNotFoundWithinBudget(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}}, nil); err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(ctx context.Context) (graphquery.TraversalQuery, error) {
		engine, buildErr := querycompose.NewEngine(ctx, graph)
		if buildErr != nil {
			return nil, buildErr
		}
		return engine.Traverse, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs:        []string{"source"},
		TargetIDs:        []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairNoPath {
		t.Fatalf("pairs = %+v gaps=%+v truncated=%t", result.Pairs, result.Gaps, result.Truncated)
	}
}

func TestServiceReportsScopedEndpointOutsideFilter(t *testing.T) {
	ctx := context.Background()
	graph := graphmemory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, WorkspaceID: "a"},
		{ID: "sink", Kind: basetypes.KindFunction, WorkspaceID: "b"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	service, err := New(graph, func(context.Context) (graphquery.TraversalQuery, error) {
		t.Fatal("traversal must not run for an invalid scoped endpoint")
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Query(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"source"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			WorkspaceID: "a",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 1 || result.Pairs[0].State != toolscontract.FlowPairTargetMissing {
		t.Fatalf("pairs = %+v, want target_missing", result.Pairs)
	}
}

// TestProjectedPathIdentityCollision injects a collision without depending on digest probability.
func TestProjectedPathIdentityCollision(t *testing.T) {
	index := make(map[string]toolscontract.GraphPath)
	original := toolscontract.GraphPath{ID: "A", NodeIDs: []string{"original"}}
	if err := registerProjectedPath(index, original); err != nil {
		t.Fatal(err)
	}
	same := original
	same.Explanations = []string{"summary"}
	if err := registerProjectedPath(index, same); err != nil {
		t.Fatal(err)
	}
	distinct := toolscontract.GraphPath{ID: original.ID, NodeIDs: []string{"distinct"}}
	if err := registerProjectedPath(index, distinct); err != errPathIdentityCollision {
		t.Fatalf("expected identity collision, got %v", err)
	}
	if got := index[original.ID]; !slices.Equal(got.NodeIDs, original.NodeIDs) {
		t.Fatalf("collision replaced original path: %+v", got)
	}
}
