package valueflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeValueFlowIndexRequest preserves extraction limits and test inclusion explicitly.
func TestNativeValueFlowIndexRequest(t *testing.T) {
	for _, include := range []bool{false, true} {
		producer := Producer{Root: "root", IncludeTestFiles: include}
		build := enrichment.BuildRequest{Candidates: []enrichment.FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "owner"}}, Budget: enrichment.FullValueFlowBudget{MaxCandidates: 2, MaxValueFlowEdges: 3, MaxFunctionComplexity: 4, MaxLoopDepth: 5}}
		request := producer.IndexRequest(build, "out.sqlite")
		if request.OutputPath != "out.sqlite" || request.IndexConfig.ExcludeTests == include || request.IndexConfig.EnableLSP || request.IndexConfig.EnableSCIP {
			t.Fatalf("request=%+v", request)
		}
		if !reflect.DeepEqual(request.IndexConfig.FullValueFlowCandidates, []string{"owner"}) {
			t.Fatalf("candidates=%v", request.IndexConfig.FullValueFlowCandidates)
		}
		options := request.IndexConfig.ParserOptions
		if options.MaxFullValueFlowCandidates != 2 || options.MaxFullValueFlowEdges != 3 || options.MaxFullValueFlowComplexity != 4 || options.MaxFullValueFlowLoopDepth != 5 {
			t.Fatalf("options=%+v", options)
		}
	}
	request := (Producer{}).IndexRequest(enrichment.BuildRequest{}, "out.sqlite")
	if request.IndexConfig.ParserOptions.MaxFullValueFlowCandidates != enrichment.DefaultFullValueFlowBudget().MaxCandidates {
		t.Fatal("default budget lost")
	}
}

// TestNativeValueFlowCollect retains native facts while isolating unrelated owner evidence.
func TestNativeValueFlowCollect(t *testing.T) {
	store := graph_memory.New()
	nodes := []*basetypes.Node{{ID: "x", Name: "x", Kind: basetypes.KindVariable, FilePath: "a.go"}, {ID: "y", Name: "y", Kind: basetypes.KindVariable, FilePath: "a.go"}}
	edges := []*basetypes.Edge{
		{From: "x", To: "y", Kind: basetypes.EdgeValueFlow, SourceFile: "a.go", Meta: map[string]any{basetypes.MetaCallerCallable: "owner", basetypes.MetaArgIndex: 1}},
		{From: "y", To: "x", Kind: basetypes.EdgeReads, SourceFile: "a.go"},
		{From: "x", To: "y", Kind: basetypes.EdgeWrites, SourceFile: "b.go", Meta: map[string]any{basetypes.MetaCallerCallable: "other"}},
	}
	if err := store.AddBatchContext(t.Context(), nodes, edges); err != nil {
		t.Fatal(err)
	}
	candidates := []enrichment.FullValueFlowCandidate{{FilePath: "a.go", FunctionID: "owner"}}
	facts, err := Collect(t.Context(), store, candidates)
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Edges) != 2 || len(facts.Nodes) != 2 || facts.CandidateKey != enrichment.CandidateSetIdentity(candidates) {
		t.Fatalf("facts=%+v", facts)
	}
	if !reflect.DeepEqual(facts.GapCodes, []string{graphquery.GapCallerMissing, graphquery.GapCandidateScopeUnresolved}) {
		t.Fatalf("gaps=%v", facts.GapCodes)
	}
	var candidateEdge *basetypes.Edge
	for _, edge := range facts.Edges {
		if edge.Kind == basetypes.EdgeReads {
			candidateEdge = edge
		}
	}
	if candidateEdge == nil || candidateEdge.Meta[basetypes.MetaCandidate] != true || candidateEdge.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusUnresolved {
		t.Fatalf("candidate=%+v", candidateEdge)
	}
	facts.Nodes[0].Name = "changed"
	if nodes[0].Name != "x" {
		t.Fatal("native nodes alias extraction storage")
	}
	all, err := Collect(t.Context(), store, nil)
	if err != nil || len(all.Edges) != 3 {
		t.Fatalf("unscoped=%+v error=%v", all, err)
	}
	if _, err := Collect(t.Context(), nil, nil); !errors.Is(err, graph_store.ErrContextReaderUnavailable) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Collect(ctx, store, candidates); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled=%v", err)
	}
}

// TestNativeValueFlowProducerFailureCleanup checks failed generation and preflight cancellation.
func TestNativeValueFlowProducerFailureCleanup(t *testing.T) {
	if _, err := (Producer{}).Produce(nil, enrichment.BuildRequest{}); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Producer{}).Produce(ctx, enrichment.BuildRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if facts, err := (Producer{Root: filepath.Join(t.TempDir(), "absent")}).Produce(t.Context(), enrichment.BuildRequest{}); err == nil || facts != nil {
		t.Fatalf("facts=%+v error=%v", facts, err)
	}
	path := filepath.Join(t.TempDir(), "index.sqlite")
	for _, suffix := range []string{"", walSuffix, sharedMemorySuffix} {
		if err := os.WriteFile(path+suffix, []byte("temporary"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := removeIndex(path); err != nil {
		t.Fatal(err)
	}
	if err := removeIndex(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "unexpected"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := removeIndex(path); err == nil {
		t.Fatal("unexpected directory contents were silently removed")
	}
}
