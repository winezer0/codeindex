package indexer

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/parser/basetypes"
)

func TestPendingDataflowStoreProcessesBatchesAndRetainsSurvivors(t *testing.T) {
	store := newPendingDataflowStoreWithLimit(64)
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
	store := newPendingDataflowStoreWithLimit(64)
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
	store := newPendingDataflowStoreWithLimit(64)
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
	store := newPendingDataflowStoreWithLimit(1)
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
	store := newPendingDataflowStoreWithLimits(1, 32)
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
	store := newPendingDataflowStoreWithLimit(1024)
	defer store.Close()
	from := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "value", IsResolved: false}).ToNodeID()
	to := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "target", IsResolved: true}).ToNodeID()
	first := &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeValueFlow, SourceFile: "flow.go", Line: 10}
	second := &basetypes.Edge{From: from, To: to, Kind: basetypes.EdgeValueFlow, SourceFile: "flow.go", Line: 20}
	if err := graph.AddBatchContext(ctx, nil, []*basetypes.Edge{first, second}); err != nil {
		t.Fatal(err)
	}
	idx := &Indexer{
		graph: graph, pendingDataflowStore: store,
		prectx: &precontext.Context{Repo: precontext.RepoContext{RepoPrefix: "repo", WorkspaceID: "workspace"}},
	}
	if err := idx.detachPreexistingDataflowEdges(ctx); err != nil {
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

func TestFinalizePendingDataflowReturnsBoundedEvidence(t *testing.T) {
	store := newPendingDataflowStoreWithLimit(64)
	defer store.Close()
	sourceID := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "source"}).ToNodeID()
	targetID := (basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "target"}).ToNodeID()
	if err := store.Append(context.Background(), []basetypes.DataflowFact{
		{Kind: basetypes.EdgeValueFlow, SourceKey: sourceID, TargetID: targetID, SourceFile: "flow.go", Line: 9},
	}); err != nil {
		t.Fatal(err)
	}
	idx := &Indexer{pendingDataflowStore: store}
	count, evidence, err := idx.finalizePendingDataflow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(evidence) != 1 || evidence[0].Reason != "source_unresolved_after_resolution" {
		t.Fatalf("final evidence = count %d, evidence %#v", count, evidence)
	}
	if store.HasPending() {
		t.Fatal("finalized facts remain queued")
	}
}
