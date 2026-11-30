package graph_memory

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// TestSnapshotIndexesPreserveFactsAndIsolation checks every shard index and shared adjacency identity.
func TestSnapshotIndexesPreserveFactsAndIsolation(t *testing.T) {
	ctx := context.Background()
	g := New()
	nodes := []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Name: "Source", QualName: "pkg.Source", FilePath: "a.go", RepoPrefix: "repo", Meta: map[string]any{"nested": map[string]any{"value": "original"}}},
		{ID: "target", Kind: basetypes.KindFunction, Name: "Target", QualName: "pkg.Target", FilePath: "b.go", RepoPrefix: "repo"},
	}
	edge := &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, SourceFile: "a.go", Line: 3}
	if err := g.AddBatchContext(ctx, nodes, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	clone, err := g.cloneIndexedReadSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g.shards, clone.shards) {
		t.Fatal("clone changed shard facts, bucket order, indexes, or accounting")
	}
	out := clone.shardFor(edge.From).outEdges[edge.From][0]
	in := clone.shardFor(edge.To).inEdges[edge.To][0]
	if out != in || out == edge {
		t.Fatal("clone must share its own adjacency edge while isolating the source")
	}
	copyNode := clone.shardFor("source").nodes["source"]
	copyNode.Meta["nested"].(map[string]any)["value"] = "changed"
	if nodes[0].Meta["nested"].(map[string]any)["value"] != "original" {
		t.Fatal("clone metadata leaked into source")
	}
	if _, err := clone.ApplyEdgeMutationContext(ctx, basetypes.EdgeMutation{RemoveKeys: []basetypes.EdgeKey{basetypes.EdgeKeyOf(out)}}); err != nil {
		t.Fatal(err)
	}
	if count, err := g.EdgeCountContext(ctx); err != nil || count != 1 {
		t.Fatalf("source edge changed: %d, %v", count, err)
	}
	if err := clone.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if err := clone.VerifyEdgeIdentitiesContext(ctx); err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := g.cloneIndexedReadSnapshot(cancelled); err != context.Canceled {
		t.Fatalf("cancelled clone: %v", err)
	}
	// A caller-mutated fact must still fail the same persisted-fact validation.
	g.shardFor(edge.From).outEdges[edge.From][0].Meta = map[string]any{basetypes.MetaQueryCandidateBranch: true}
	if _, err := g.cloneIndexedReadSnapshot(ctx); err == nil {
		t.Fatal("read snapshot accepted an invalid persisted edge")
	}
}

// TestIndexedReadSessionSurvivesWritesAndReplacement exercises a live lease across publication.
func TestIndexedReadSessionSurvivesWritesAndReplacement(t *testing.T) {
	ctx := context.Background()
	g := New()
	if err := g.AddNodeContext(ctx, &basetypes.Node{ID: "original", Kind: basetypes.KindFunction, Name: "before"}); err != nil {
		t.Fatal(err)
	}
	ready, changed := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	expectedIdentity, err := g.SnapshotIdentityContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		done <- g.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
			close(ready)
			<-changed
			identity, err := reader.(*Graph).SnapshotIdentityContext(ctx)
			if err != nil || identity != expectedIdentity {
				return fmt.Errorf("read identity changed: %q, %v", identity, err)
			}
			node, err := reader.GetNodeContext(ctx, "original")
			if err != nil {
				return err
			}
			if node == nil || node.Name != "before" {
				return fmt.Errorf("read lease changed: %+v", node)
			}
			added, err := reader.GetNodeContext(ctx, "replacement")
			if err == nil && added != nil {
				return fmt.Errorf("replacement leaked into read lease: %+v", added)
			}
			return err
		})
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("lease failed before publication: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("lease did not start")
	}
	defer close(changed)
	if err := g.AddNodeContext(ctx, &basetypes.Node{ID: "original", Kind: basetypes.KindFunction, Name: "after"}); err != nil {
		t.Fatal(err)
	}
	replacement := New()
	if err := replacement.AddNodeContext(ctx, &basetypes.Node{ID: "replacement", Kind: basetypes.KindFunction}); err != nil {
		t.Fatal(err)
	}
	if err := g.ReplaceFromContext(ctx, replacement); err != nil {
		t.Fatal(err)
	}
	changed <- struct{}{}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("read lease blocked publication")
	}
}

// TestIndexedReadSnapshotConcurrentBatch checks that an index copy cannot split an atomic write.
func TestIndexedReadSnapshotConcurrentBatch(t *testing.T) {
	ctx := context.Background()
	g := New()
	write := func(name string) error {
		return g.AddBatchContext(ctx, []*basetypes.Node{
			{ID: "left", Name: name, Kind: basetypes.KindFunction},
			{ID: "right", Name: name, Kind: basetypes.KindFunction},
		}, nil)
	}
	if err := write("initial"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 100; i++ {
			if err := write(fmt.Sprint(i)); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for i := 0; i < 100; i++ {
		err := g.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
			left, err := reader.GetNodeContext(ctx, "left")
			if err != nil {
				return err
			}
			right, err := reader.GetNodeContext(ctx, "right")
			if err != nil {
				return err
			}
			if left.Name != right.Name {
				return fmt.Errorf("split batch: %q versus %q", left.Name, right.Name)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestIndexedReadSnapshotCandidateIsolation retains nested evidence without sharing mutable storage.
func TestIndexedReadSnapshotCandidateIsolation(t *testing.T) {
	ctx := context.Background()
	g := New()
	edge := &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{"nested": []any{map[string]any{"names": []string{"original"}}},
			"candidates": []basetypes.CandidateEvidence{{CandidateID: "target"}}}}
	if err := g.AddBatchContext(ctx, []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "target", Kind: basetypes.KindFunction}}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	clone, err := g.cloneIndexedReadSnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	copied := clone.shardFor("source").outEdges["source"][0]
	copied.Meta["nested"].([]any)[0].(map[string]any)["names"].([]string)[0] = "changed"
	copied.Meta["candidates"].([]basetypes.CandidateEvidence)[0].CandidateID = "changed"
	original := g.shardFor("source").outEdges["source"][0]
	if !reflect.DeepEqual(original.Meta, edge.Meta) {
		t.Fatalf("snapshot evidence leaked: %+v", original.Meta)
	}
}
