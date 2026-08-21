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
	scopeID := registerSQLiteTestScope(t, store, "mtime").ScopeID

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
			if err := replacer.ReplaceFileMtimesContext(context.Background(), scopeID, tt.input); err != nil {
				t.Fatalf("ReplaceFileMtimes: %v", err)
			}
			got, err := store.FileMtimesContext(context.Background(), scopeID)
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
	scopeID := registerSQLiteTestScope(t, store, "mtime").ScopeID
	if err := store.ReplaceFileMtimesContext(context.Background(), scopeID, map[string]int64{"a.go": 1}); err != nil {
		t.Fatalf("seed ReplaceFileMtimes: %v", err)
	}
	if err := store.ReplaceFileMtimesContext(context.Background(), scopeID, nil); err != nil {
		t.Fatalf("empty ReplaceFileMtimes: %v", err)
	}
	got, err := store.FileMtimesContext(context.Background(), scopeID)
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	want := map[string]int64{"a.go": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FileMtimes = %v, want %v", got, want)
	}
}

func TestReplaceFileMtimesCanonicalizesPaths(t *testing.T) {
	store := openMtimeTestStore(t)
	scopeID := registerSQLiteTestScope(t, store, "mtime").ScopeID
	if err := store.ReplaceFileMtimesContext(context.Background(), scopeID, map[string]int64{`src\./main.go`: 7}); err != nil {
		t.Fatalf("ReplaceFileMtimes: %v", err)
	}
	got, err := store.FileMtimesContext(context.Background(), scopeID)
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	if !reflect.DeepEqual(got, map[string]int64{"src/main.go": 7}) {
		t.Fatalf("FileMtimes = %v, want canonical path", got)
	}
}

func TestDeleteFileMtimes(t *testing.T) {
	store := openMtimeTestStore(t)
	scopeID := registerSQLiteTestScope(t, store, "mtime").ScopeID
	if err := store.ReplaceFileMtimesContext(context.Background(), scopeID, map[string]int64{"a.go": 1, "b.go": 2}); err != nil {
		t.Fatal(err)
	}
	var invalidator graph_store.ContextFileMtimeInvalidator = store
	if err := invalidator.DeleteFileMtimesContext(context.Background(), scopeID, []string{"a.go"}); err != nil {
		t.Fatal(err)
	}
	got, err := store.FileMtimesContext(context.Background(), scopeID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]int64{"b.go": 2}) {
		t.Fatalf("FileMtimes = %v, want only b.go", got)
	}
}
