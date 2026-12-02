package graph_sqlite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestCheckpointTruncateDrainsWALAndPreservesData checks physical WAL draining and unchanged graph facts.
func TestCheckpointTruncateDrainsWALAndPreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wal.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	// On-disk stores must arm the background checkpoint loop.
	if s.checkpointCancel == nil || s.checkpointDone == nil {
		t.Fatal("on-disk store did not start the WAL-checkpoint loop")
	}
	const n = 4000
	nodes := make([]*basetypes.Node, 0, n)
	for i := range n {
		nodes = append(nodes, &basetypes.Node{
			ID:       fmt.Sprintf("pkg/f.go::Sym%d", i),
			Kind:     basetypes.KindFunction,
			Name:     fmt.Sprintf("Sym%d", i),
			FilePath: "pkg/f.go",
			Language: "go",
		})
	}
	if err := s.AddBatchContext(t.Context(), nodes, nil); err != nil {
		t.Fatal(err)
	}
	result, err := s.Checkpoint(t.Context(), CheckpointTruncate)
	if err != nil || !result.Complete() {
		t.Fatalf("checkpoint: %+v, %v", result, err)
	}
	// TRUNCATE must empty the file; the retention limit is not an active WAL bound.
	if fi, err := os.Stat(path + "-wal"); err == nil {
		if fi.Size() != 0 {
			t.Fatalf("wal not drained after checkpoint: %d bytes", fi.Size())
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if got := graph_testutil.NodeCount(t, context.Background(), s); got != n {
		t.Fatalf("checkpoint lost data: NodeCount = %d, want %d", got, n)
	}
}

// TestCloseStopsCheckpointLoop verifies that Close signals the loop and waits for it to
// exit, and that calling Close twice does not panic on the stop channel.
func TestCloseStopsCheckpointLoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wal.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	done := s.checkpointDone
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("checkpoint loop did not stop within 2s of Close")
	}
	// stopCheckpointLoop is guarded by sync.Once, so a second stop is a no-op
	// rather than a close-of-closed-channel panic.
	if err := s.stopCheckpointLoop(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestInMemoryStoreSkipsCheckpointLoop confirms that an ":memory:" store (which has no WAL)
// never spawns the checkpoint goroutine.
func TestInMemoryStoreSkipsCheckpointLoop(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if s.checkpointCancel != nil || s.checkpointDone != nil {
		t.Fatal("in-memory store should not arm the WAL-checkpoint loop")
	}
}
