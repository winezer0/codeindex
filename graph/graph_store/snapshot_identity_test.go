package graph_store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// TestSnapshotIdentityBackendLifetime checks identity separation without relying on unequal mutation counts.
func TestSnapshotIdentityBackendLifetime(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			newStore := func() graph_store.Store {
				if backend == "memory" {
					return graph_memory.New()
				}
				store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := store.Close(); err != nil {
						t.Error(err)
					}
				})
				scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
				if err != nil {
					t.Fatal(err)
				}
				if err := store.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{
					ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project",
					AnalysisContractSnapshot: analysiscontract.ContractSnapshot(),
				}); err != nil {
					t.Fatal(err)
				}
				return store
			}
			first, second := newStore(), newStore()
			firstRevision, err := graph_store.CurrentAnalysisRevision(t.Context(), first)
			if err != nil {
				t.Fatal(err)
			}
			secondRevision, err := graph_store.CurrentAnalysisRevision(t.Context(), second)
			if err != nil || firstRevision.CacheKey() != secondRevision.CacheKey() {
				t.Fatalf("equal-revision precondition failed: %v", err)
			}
			firstID, err := graph_store.CurrentSnapshotIdentity(t.Context(), first)
			if err != nil || firstID == "" {
				t.Fatalf("first identity = %q, %v", firstID, err)
			}
			secondID, err := graph_store.CurrentSnapshotIdentity(t.Context(), second)
			if err != nil || secondID == "" || firstID == secondID {
				t.Fatalf("backend identities collided: first=%q second=%q error=%v", firstID, secondID, err)
			}
			for attempt := 0; attempt < 2; attempt++ {
				err := first.(graph_store.ContextReadSessionProvider).WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
					got, err := graph_store.CurrentSnapshotIdentity(t.Context(), reader)
					if err != nil || got != firstID {
						t.Fatalf("read lease identity = %q, %v; want %q", got, err, firstID)
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			canceled, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := graph_store.CurrentSnapshotIdentity(canceled, first); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled identity error = %v", err)
			}
		})
	}
}

// TestSnapshotIdentityMemoryPublication ensures repeated replacement cannot rewind an owner's revision.
func TestSnapshotIdentityMemoryPublication(t *testing.T) {
	owner, source := graph_memory.New(), graph_memory.New()
	previous, err := graph_store.CurrentSnapshotIdentity(t.Context(), owner)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		if err := owner.ReplaceFromContext(t.Context(), source); err != nil {
			t.Fatal(err)
		}
		identity, err := graph_store.CurrentSnapshotIdentity(t.Context(), owner)
		if err != nil || identity == "" || identity == previous {
			t.Fatalf("publication %d reused identity %q: %v", attempt, identity, err)
		}
		previous = identity
	}
}
