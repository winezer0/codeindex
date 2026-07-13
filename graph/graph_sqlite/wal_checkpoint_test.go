package graph_sqlite

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/winezer0/parser/basetypes"
)

// TestCheckpointWALBoundsFileAndPreservesData 写入足够行以将页面推入
// -wal 文件, 然后强制进行 TRUNCATE 检查点, 断言 WAL 被排空
// （远低于 journal_size_limit 限制）, 且不丢失任何数据。
func TestCheckpointWALBoundsFileAndPreservesData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wal.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	// On-disk stores must arm the background checkpoint loop.
	if s.stopCheckpoint == nil || s.checkpointDone == nil {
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
	s.AddBatch(nodes, nil)

	if err := s.CheckpointWAL(); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}

	// journal_size_limit caps the WAL at 64 MiB; after a TRUNCATE checkpoint
	// with no concurrent reader it should be far smaller still.
	if fi, err := os.Stat(path + "-wal"); err == nil && fi.Size() > 64<<20 {
		t.Fatalf("wal not bounded after checkpoint: %d bytes", fi.Size())
	}

	if got := s.NodeCount(); got != n {
		t.Fatalf("checkpoint lost data: NodeCount = %d, want %d", got, n)
	}
}

// TestCloseStopsCheckpointLoop 验证 Close 向循环发出信号并等待其退出,
// 且两次调用 Close 不会在停止通道上触发 panic。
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
	s.stopCheckpointLoop()
}

// TestInMemoryStoreSkipsCheckpointLoop 确认 ":memory:" 存储（没有 WAL）
// 永远不会生成检查点 goroutine。
func TestInMemoryStoreSkipsCheckpointLoop(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if s.stopCheckpoint != nil || s.checkpointDone != nil {
		t.Fatal("in-memory store should not arm the WAL-checkpoint loop")
	}
}
