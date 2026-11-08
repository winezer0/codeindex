package queryserv

import (
	"context"
	"errors"
	"reflect"
	"testing"

	graphmemory "github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestPublicFlowNeighborhoodPreservesDirectionAndRootIdentity covers the public application boundary.
func TestPublicFlowNeighborhoodPreservesDirectionAndRootIdentity(t *testing.T) {
	service := newNeighborhoodService(t)
	tests := []struct {
		name      string
		direction toolscontract.FlowDirection
		roots     []string
		states    []toolscontract.FlowRootState
		path      []string
	}{
		{"forward", toolscontract.FlowDirectionForward, []string{"source", "alone", "missing"}, []toolscontract.FlowRootState{toolscontract.FlowRootFound, toolscontract.FlowRootNoPath, toolscontract.FlowRootMissing}, []string{"source", "middle", "sink"}},
		{"reverse", toolscontract.FlowDirectionReverse, []string{"sink", "alone", "missing"}, []toolscontract.FlowRootState{toolscontract.FlowRootFound, toolscontract.FlowRootNoPath, toolscontract.FlowRootMissing}, []string{"source", "middle", "sink"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := service.QueryFlowNeighborhood(t.Context(), toolscontract.FlowNeighborhoodRequest{
				RootIDs: test.roots, Direction: test.direction,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 4, Limit: 8},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Roots) != len(test.roots) {
				t.Fatalf("roots = %+v", got.Roots)
			}
			for index, root := range got.Roots {
				if root.RootID != test.roots[index] || root.State != test.states[index] {
					t.Fatalf("root[%d] = %+v, want %q %q", index, root, test.roots[index], test.states[index])
				}
			}
			if len(got.Paths) != 1 || !reflect.DeepEqual(got.Paths[0].NodeIDs, test.path) {
				t.Fatalf("paths = %+v", got.Paths)
			}
			if !reflect.DeepEqual(got.Roots[0].PathIDs, []string{got.Paths[0].ID}) || got.Paths[0].Classification != toolscontract.FlowPathExecutionOnly {
				t.Fatalf("root/path association = %+v", got)
			}
			if got.AnalysisRevision.ParserContractRevision == 0 || got.Budget.MaxDepth != 4 || got.EffectiveOptions.Limit != 8 || got.Direction != test.direction {
				t.Fatalf("effective policy = %+v", got)
			}
			ids := make([]string, len(got.Nodes))
			for index, node := range got.Nodes {
				ids[index] = node.ID
			}
			if !reflect.DeepEqual(ids, []string{"alone", "middle", "sink", "source"}) || len(got.Edges) != 2 {
				t.Fatalf("graph evidence nodes=%v edges=%+v", ids, got.Edges)
			}
		})
	}
}

// TestPublicFlowNeighborhoodRejectsInvalidOrStaleQueries prevents silent semantic fallback.
func TestPublicFlowNeighborhoodRejectsInvalidOrStaleQueries(t *testing.T) {
	service := newNeighborhoodService(t)
	valid := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{"source"}, Direction: toolscontract.FlowDirectionForward,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}}
	tests := []struct {
		name string
		edit func(*toolscontract.FlowNeighborhoodRequest)
		want error
	}{
		{"empty roots", func(req *toolscontract.FlowNeighborhoodRequest) { req.RootIDs = nil }, toolscontract.ErrEmptyQuery},
		{"missing direction", func(req *toolscontract.FlowNeighborhoodRequest) { req.Direction = "" }, toolscontract.ErrInvalidFlowQuery},
		{"unsupported direction", func(req *toolscontract.FlowNeighborhoodRequest) { req.Direction = "both" }, toolscontract.ErrInvalidFlowQuery},
		{"unsupported profile", func(req *toolscontract.FlowNeighborhoodRequest) { req.Profile = "invalid" }, toolscontract.ErrInvalidFlowQuery},
		{"stale revision", func(req *toolscontract.FlowNeighborhoodRequest) { req.ExpectedRevision = "old" }, toolscontract.ErrRevisionMismatch},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := valid
			test.edit(&req)
			if _, err := service.QueryFlowNeighborhood(t.Context(), req); !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := service.QueryFlowNeighborhood(ctx, valid); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query error = %v", err)
	}
	valid.Language = "java"
	got, err := service.QueryFlowNeighborhood(t.Context(), valid)
	if err != nil || len(got.Roots) != 1 || got.Roots[0].State != toolscontract.FlowRootMissing {
		t.Fatalf("out-of-scope root = %+v, error = %v", got, err)
	}
}

// TestPublicFlowNeighborhoodAndPairShareCanonicalEvidence checks both public paths use one projection.
func TestPublicFlowNeighborhoodAndPairShareCanonicalEvidence(t *testing.T) {
	service := newNeighborhoodService(t)
	options := toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 4, Limit: 8,
		Languages: []string{"go"}, TargetArgIndexes: map[string][]int{"sink": {1}}}
	neighborhood, err := service.QueryFlowNeighborhood(t.Context(), toolscontract.FlowNeighborhoodRequest{
		FlowQueryOptions: options, RootIDs: []string{"source"}, Direction: toolscontract.FlowDirectionForward,
	})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{FlowQueryOptions: options,
		SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(neighborhood.Paths, pair.Paths) || !reflect.DeepEqual(neighborhood.Edges, pair.Edges) || !neighborhood.AnalysisRevision.Equal(pair.AnalysisRevision) {
		t.Fatalf("public evidence differs: neighborhood=%+v pair=%+v", neighborhood, pair)
	}
	options.Languages[0], options.TargetArgIndexes["sink"][0] = "changed", 99
	if neighborhood.EffectiveOptions.Languages[0] != "go" || neighborhood.EffectiveOptions.TargetArgIndexes["sink"][0] != 1 {
		t.Fatalf("result borrowed request slices: %+v", neighborhood.EffectiveOptions)
	}
	neighborhood.Nodes[2].Meta[basetypes.MetaParameterKind] = "changed"
	again, err := service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall}, SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range again.Nodes {
		if node.ID == "source" && (node.StartCol != 3 || node.Meta[basetypes.MetaParameterKind] != "original") {
			t.Fatalf("node source evidence was mutated: %+v", node)
		}
	}
}

// TestPublicFlowNeighborhoodMemorySQLiteParity checks native backends over the same indexed facts.
func TestPublicFlowNeighborhoodMemorySQLiteParity(t *testing.T) {
	services := newParityServices(t)
	for _, direction := range []toolscontract.FlowDirection{toolscontract.FlowDirectionForward, toolscontract.FlowDirectionReverse} {
		t.Run(string(direction), func(t *testing.T) {
			root := parityID("main.go::Handle")
			if direction == toolscontract.FlowDirectionReverse {
				root = parityID("std::os/exec::Command")
			}
			req := toolscontract.FlowNeighborhoodRequest{RootIDs: []string{root, "missing"}, Direction: direction,
				FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 4, Limit: 8}}
			memory, err := services.memory.QueryFlowNeighborhood(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			sqlite, err := services.sqlite.QueryFlowNeighborhood(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			memory.AnalysisRevision = sqlite.AnalysisRevision
			memory.SnapshotIdentity = sqlite.SnapshotIdentity
			if !reflect.DeepEqual(memory, sqlite) {
				t.Fatalf("backend evidence differs: memory=%+v sqlite=%+v", memory, sqlite)
			}
		})
	}
}

// newNeighborhoodService builds an isolated graph, not a language integration fixture.
// TestPublicFlowNeighborhoodRetainsCycleAdjacency checks evidence without inventing a leaf path.
func TestPublicFlowNeighborhoodRetainsCycleAdjacency(t *testing.T) {
	graph := graphmemory.New()
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "a", Kind: basetypes.KindFunction}, {ID: "b", Kind: basetypes.KindFunction}},
		[]*basetypes.Edge{{From: "a", To: "b", Kind: basetypes.EdgeCalls}, {From: "b", To: "a", Kind: basetypes.EdgeCalls}}); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.CloseSourceOperations() })
	got, err := service.QueryFlowNeighborhood(t.Context(), toolscontract.FlowNeighborhoodRequest{
		RootIDs: []string{"a"}, Direction: toolscontract.FlowDirectionForward,
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, MaxDepth: 5, Limit: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Truncated || len(got.Paths) != 0 || len(got.Roots) != 1 || got.Roots[0].State != toolscontract.FlowRootFound {
		t.Fatalf("cycle outcome = %+v", got)
	}
	if len(got.Edges) != 2 || len(got.Roots[0].EdgeIDs) != 2 {
		t.Fatalf("cycle graph evidence = %+v", got)
	}
	ids := make(map[string]bool)
	for _, edge := range got.Edges {
		if edge.ID == "" {
			t.Fatalf("edge has no stable reference: %+v", edge)
		}
		ids[edge.ID] = true
	}
	for _, id := range got.Roots[0].EdgeIDs {
		if !ids[id] {
			t.Fatalf("root refers to absent edge %q", id)
		}
	}
}

// newNeighborhoodService builds an isolated graph, not a language integration fixture.
func newNeighborhoodService(t *testing.T) *Service {
	t.Helper()
	graph := graphmemory.New()
	nodes := []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Language: "go", FilePath: "graph.go", StartLine: 1, StartCol: 3, Meta: map[string]any{basetypes.MetaParameterKind: "original"}},
		{ID: "middle", Kind: basetypes.KindFunction, Language: "go"},
		{ID: "sink", Kind: basetypes.KindFunction, Language: "go"},
		{ID: "alone", Kind: basetypes.KindFunction, Language: "go"},
	}
	if err := graph.AddBatchContext(t.Context(), nodes, []*basetypes.Edge{{From: "source", To: "middle", Kind: basetypes.EdgeCalls}, {From: "middle", To: "sink", Kind: basetypes.EdgeCalls}}); err != nil {
		t.Fatal(err)
	}
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.CloseSourceOperations() })
	return service
}
