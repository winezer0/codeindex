package dataflow

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestPendingNativeFactSurvivesSpillAndRescope verifies virtual identity outside the parser process.
func TestPendingNativeFactSurvivesSpillAndRescope(t *testing.T) {
	source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "load", Language: basetypes.LanguageGo}
	source.ID = source.NativeNodeID()
	target := (basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "value", IsResolved: true}).NativeNodeID()
	store := NewStoreWithLimit(1)
	defer store.Close()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeReturnsTo, SourceKey: source.ID, UnresolvedSource: source.Clone(),
		TargetID: target, CalleeTarget: source.ID, SourceFile: "main.go"}
	if err := store.Append(t.Context(), []basetypes.DataflowFact{fact}); err != nil {
		t.Fatal(err)
	}
	if store.file == nil {
		t.Fatal("pending fact did not spill")
	}
	processed, err := store.Process(t.Context(), 1, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		RescopePendingFact(&batch[0], ScopeOptions{
			ProjectIDForFile:  func(string) string { return "project" },
			ScopeIDForProject: func(string) (string, error) { return "scope", nil },
		})
		actual, ok := batch[0].UnresolvedSourceInfo()
		source.ScopeID = "scope"
		source.ID = source.NativeNodeID()
		if !ok || actual != source || batch[0].CalleeTarget != source.ID || batch[0].TargetID != target {
			t.Fatalf("spilled source or target changed incorrectly: %+v", batch[0])
		}
		return nil, 1, nil
	})
	if err != nil || processed != 1 {
		t.Fatalf("process resolved=%d err=%v", processed, err)
	}
}

// TestPendingNativeFactRestoresIndependentMemorySnapshot checks retry ownership of source facts.
func TestPendingNativeFactRestoresIndependentMemorySnapshot(t *testing.T) {
	ctx := t.Context()
	store := NewStore()
	defer store.Close()
	source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "load"}
	source.ID = source.NativeNodeID()
	node := &basetypes.Node{Kind: basetypes.KindLocal, Name: "value"}
	node.ID = node.IdentityTarget().NativeNodeID()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeReturnsTo, SourceKey: source.ID, UnresolvedSource: source.Clone(),
		TargetID: node.ID, CalleeTarget: source.ID}
	if err := store.Append(ctx, []basetypes.DataflowFact{fact}); err != nil {
		t.Fatal(err)
	}
	fact.UnresolvedSource.Name = "mutated input"
	if _, err := store.Process(ctx, 0, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		batch[0].UnresolvedSource.Name = "mutated failed batch"
		return nil, 0, context.Canceled
	}); err != context.Canceled || !store.HasPending() {
		t.Fatalf("processor failure did not retain its input: %v", err)
	}
	_, err := store.Process(ctx, 1, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		if actual, ok := batch[0].UnresolvedSourceInfo(); !ok || actual != source {
			t.Fatalf("retry shared mutable source facts: %+v", batch[0])
		}
		AnnotatePendingDataflowProducers(&basetypes.ExtractionResult{Nodes: []*basetypes.Node{node}, PendingDataflowFacts: batch})
		return batch, 0, nil
	})
	if err != nil || node.Meta[basetypes.MetaCalleeTarget] != source.ID || !store.HasPending() {
		t.Fatalf("retry lost its producer relation: meta=%+v err=%v", node.Meta, err)
	}
	if err := store.Reset(); err != nil || store.HasPending() {
		t.Fatalf("pending facts survived a reset: %v", err)
	}
}

// TestDetachNativeSourceRetainsEdgeOnStoreFailure guards the graph-to-pending handoff.
func TestDetachNativeSourceRetainsEdgeOnStoreFailure(t *testing.T) {
	ctx := t.Context()
	graph := graph_memory.New()
	source := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "load"}
	source.ID = source.NativeNodeID()
	edge := &basetypes.Edge{From: source.ID, UnresolvedSource: source.Clone(), To: "result", Kind: basetypes.EdgeReturnsTo}
	if err := graph.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if err := DetachPreexistingDataflowEdges(ctx, graph, nil, nil); err == nil {
		t.Fatal("detachment accepted an unavailable pending store")
	}
	limited := NewStoreWithLimits(1, 1)
	defer limited.Close()
	if err := DetachPreexistingDataflowEdges(ctx, graph, limited, nil); err == nil {
		t.Fatal("pending spill unexpectedly accepted the source")
	}
	if edges, err := graph.GetOutEdgesContext(ctx, source.ID); err != nil || len(edges) != 1 {
		t.Fatalf("failed detachment lost the source edge: %v, %v", edges, err)
	}

	store := NewStore()
	defer store.Close()
	if err := DetachPreexistingDataflowEdges(ctx, graph, store, func(fact *basetypes.DataflowFact) { fact.RescopeSource("scope") }); err != nil {
		t.Fatal(err)
	}
	if edges, err := graph.GetOutEdgesContext(ctx, source.ID); err != nil || len(edges) != 0 {
		t.Fatalf("successful detachment left the provisional edge: %v, %v", edges, err)
	}
	processed, err := store.Process(ctx, 1, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		source.ScopeID = "scope"
		source.ID = source.NativeNodeID()
		if actual, ok := batch[0].UnresolvedSourceInfo(); !ok || actual != source {
			t.Fatalf("stored source facts were not retained: %+v", batch[0])
		}
		return nil, 1, nil
	})
	if err != nil || processed != 1 {
		t.Fatalf("processed facts = %d, err = %v", processed, err)
	}
}

func TestPendingDataflowStoreProcessesBatchesAndRetainsSurvivors(t *testing.T) {
	store := NewStoreWithLimit(64)
	defer store.Close()
	facts := []basetypes.DataflowFact{
		{Kind: basetypes.EdgeArgOf, SourceKey: "UNRS::a", TargetID: "NODE::a", SourceFile: "a.go"},
		{Kind: basetypes.EdgeArgOf, SourceKey: "UNRS::b", TargetID: "NODE::b", SourceFile: "b.go"},
	}
	if err := store.Append(context.Background(), facts); err != nil {
		t.Fatal(err)
	}
	if !store.HasPending() || store.file == nil {
		t.Fatal("expected pending facts to spill to a temporary file")
	}
	resolved, err := store.Process(context.Background(), 1, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		if batch[0].SourceKey == "UNRS::a" {
			return nil, 1, nil
		}
		return batch, 0, nil
	})
	if err != nil || resolved != 1 {
		t.Fatalf("process resolved=%d err=%v, want one resolved fact", resolved, err)
	}
	if !store.HasPending() {
		t.Fatal("unresolved fact was lost")
	}
}
func TestPendingDataflowStoreKeepsFactsOnProcessorError(t *testing.T) {
	store := NewStoreWithLimit(64)
	defer store.Close()
	fact := basetypes.DataflowFact{Kind: basetypes.EdgeValueFlow, SourceKey: "UNRS::x", TargetID: "NODE::x", SourceFile: strings.Repeat("x", 80)}
	if err := store.Append(context.Background(), []basetypes.DataflowFact{fact}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Process(context.Background(), 1, func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		return nil, 0, context.Canceled
	}); err == nil || !store.HasPending() {
		t.Fatalf("processor failure lost pending fact: err=%v", err)
	}
}
func TestPendingDataflowStoreHonorsCancellationWithoutDetaching(t *testing.T) {
	store := NewStoreWithLimit(64)
	defer store.Close()
	if err := store.Append(context.Background(), []basetypes.DataflowFact{{SourceKey: "UNRS::cancel"}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Process(ctx, 1, func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		t.Fatal("processor must not run for a canceled context")
		return nil, 0, nil
	}); err == nil || !store.HasPending() {
		t.Fatalf("canceled process changed pending state: err=%v", err)
	}
}
func TestPendingDataflowStoreRejectsTruncatedSpill(t *testing.T) {
	store := NewStoreWithLimit(1)
	defer store.Close()
	if err := store.Append(context.Background(), []basetypes.DataflowFact{{SourceKey: "UNRS::truncated", TargetID: "NODE::target"}}); err != nil {
		t.Fatal(err)
	}
	if store.file == nil {
		t.Fatal("expected a spill file")
	}
	if err := store.file.Truncate(2); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Process(context.Background(), 1, func([]basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		return nil, 0, nil
	}); err == nil || !store.HasPending() {
		t.Fatalf("truncated spill was accepted or fact was lost: err=%v", err)
	}
}
func TestPendingDataflowStoreRejectsSpillLimit(t *testing.T) {
	store := NewStoreWithLimits(1, 32)
	defer store.Close()
	err := store.Append(context.Background(), []basetypes.DataflowFact{{
		Kind: basetypes.EdgeValueFlow, SourceKey: "UNRS::spill-limit", TargetID: "NODE::target",
	}})
	if err == nil || !strings.Contains(err.Error(), "spill exceeds 32 bytes") {
		t.Fatalf("spill limit error = %v", err)
	}
}
func TestDetachPreexistingDataflowEdgesRemovesExactCallSite(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	store := NewStoreWithLimit(1024)
	defer store.Close()
	from := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "value", IsResolved: false}).ToNodeID()
	to := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "target", IsResolved: true}).ToNodeID()
	first := &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeValueFlow, SourceFile: "flow.go", Line: 10}
	second := &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeValueFlow, SourceFile: "flow.go", Line: 20}
	if err := graph.AddBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := DetachPreexistingDataflowEdges(ctx, graph, store, nil); err != nil {
		t.Fatal(err)
	}
	edges, err := graph.AllEdgesContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 0 {
		t.Fatalf("preexisting dataflow edges = %d, want 0", len(edges))
	}
	var lines []int
	if _, err := store.Process(ctx, 10, func(batch []basetypes.DataflowFact) ([]basetypes.DataflowFact, int, error) {
		for _, fact := range batch {
			lines = append(lines, fact.Line)
		}
		return nil, 0, nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != 10 || lines[1] != 20 {
		t.Fatalf("migrated dataflow lines = %v, want [10 20]", lines)
	}
}
