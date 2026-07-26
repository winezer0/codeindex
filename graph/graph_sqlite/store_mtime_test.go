package graph_sqlite_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
)

func openTestStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestSQLiteFileMtimeRoundTrip(t *testing.T) {
	store := openTestStore(t)
	if err := store.SetFileMtime("repoA", "a/one.go", 100); err != nil {
		t.Fatalf("SetFileMtime: %v", err)
	}
	if err := store.SetFileMtime("repoA", "a/two.go", 200); err != nil {
		t.Fatalf("SetFileMtime: %v", err)
	}
	batch := map[string]int64{"a/two.go": 250, "a/three.go": 300, "a/four.go": 400}
	if err := store.BulkSetFileMtimes("repoA", batch); err != nil {
		t.Fatalf("BulkSetFileMtimes: %v", err)
	}
	want := map[string]int64{"a/one.go": 100, "a/two.go": 250, "a/three.go": 300, "a/four.go": 400}
	got, err := store.FileMtimes("repoA")
	if err != nil {
		t.Fatalf("FileMtimes: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FileMtimes(repoA) = %v, want %v", got, want)
	}
	if loaded := store.LoadFileMtimes("repoA"); !reflect.DeepEqual(loaded, want) {
		t.Fatalf("LoadFileMtimes(repoA) = %v, want %v", loaded, want)
	}
	if err := store.SetFileMtime("repoB", "b/x.go", 999); err != nil {
		t.Fatalf("SetFileMtime repoB: %v", err)
	}
	if got, _ := store.FileMtimes("repoA"); !reflect.DeepEqual(got, want) {
		t.Fatalf("repoA changed after repoB write: %v", got)
	}
	empty, err := store.FileMtimes("nope")
	if err != nil || len(empty) != 0 {
		t.Fatalf("FileMtimes(unknown) = %v, %v; want empty, nil", empty, err)
	}
	if loaded := store.LoadFileMtimes("nope"); loaded != nil {
		t.Fatalf("LoadFileMtimes(unknown) = %v, want nil", loaded)
	}
	if err := store.BulkSetFileMtimes("repoA", nil); err != nil {
		t.Fatalf("BulkSetFileMtimes(nil): %v", err)
	}
}
