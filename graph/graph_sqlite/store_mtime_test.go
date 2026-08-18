package graph_sqlite_test

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
)

func openMtimeTestStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "mtime.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestReplaceFileMtimes(t *testing.T) {
	store := openMtimeTestStore(t)
	var replacer graph_store.ContextFileMtimeReplacer = store

	tests := []struct {
		name  string
		input map[string]int64
		want  map[string]int64
	}{
		{name: "initial snapshot", input: map[string]int64{"a.go": 1, "b.go": 2}, want: map[string]int64{"a.go": 1, "b.go": 2}},
		{name: "authoritative replacement", input: map[string]int64{"b.go": 3}, want: map[string]int64{"b.go": 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := replacer.ReplaceFileMtimesContext(context.Background(), "repo", tt.input); err != nil {
				t.Fatalf("ReplaceFileMtimes: %v", err)
			}
			got, err := store.FileMtimesContext(context.Background(), "repo")
			if err != nil {
				t.Fatalf("FileMtimes: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("FileMtimes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReplaceFileMtimesEmptySnapshotIsNoOp(t *testing.T) {
	store := openMtimeTestStore(t)
	if err := store.ReplaceFileMtimesContext(context.Background(), "repo", map[string]int64{"a.go": 1}); err != nil {
		t.Fatalf("seed ReplaceFileMtimes: %v", err)
	}
	if err := store.ReplaceFileMtimesContext(context.Background(), "repo", nil); err != nil {
		t.Fatalf("empty ReplaceFileMtimes: %v", err)
	}
	got, err := store.FileMtimesContext(context.Background(), "repo")
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	want := map[string]int64{"a.go": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FileMtimes = %v, want %v", got, want)
	}
}
