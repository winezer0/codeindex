package seed

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// snapshotOnlyReader preserves the reference resolver without optional query pushdown.
type snapshotOnlyReader struct{ graph_store.ContextQueryReader }

// failingSnapshotReader preserves backend errors on the non-catalog fallback.
type failingSnapshotReader struct {
	graph_store.ContextQueryReader
	err error
}

// AllNodesContext returns a genuine read failure without manufacturing an empty catalog.
func (r failingSnapshotReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	return nil, r.err
}

// TestSeedPushdownFallbackReadFailure prevents backend failure from becoming no matches.
func TestSeedPushdownFallbackReadFailure(t *testing.T) {
	failure := errors.New("snapshot read failed")
	reader := failingSnapshotReader{ContextQueryReader: graph_memory.New(), err: failure}
	_, err := NewSeedResolver(reader).Resolve(t.Context(), SeedQuery{Text: "QueryContext"}, SeedResolvePolicy{AllowTextIdentityLookup: true})
	if !errors.Is(err, failure) {
		t.Fatalf("read failure was lost: %v", err)
	}
}

// noSnapshotReader detects accidental full scans in optimized endpoint resolution.
type noSnapshotReader struct {
	graph_store.ContextStructuredQueryReader
}

// AllNodesContext fails if endpoint resolution reads unrelated graph diagnostics.
func (noSnapshotReader) AllNodesContext(context.Context) ([]*basetypes.Node, error) {
	panic("seed resolution must push exact name predicates into its snapshot")
}

// TestSeedQueryPushdownParity preserves duplicate identities, casing, scope and truncation.
func TestSeedQueryPushdownParity(t *testing.T) {
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlite.Close(); err != nil {
			t.Error(err)
		}
	})
	for _, pkg := range []string{"app", "other"} {
		node := seedMethod("", pkg+".DB.QueryContext", pkg, "DB", basetypes.ModuleLocalProject)
		for _, writer := range []graph_store.ContextGraphWriter{memory, sqlite} {
			if err := writer.AddNodeContext(t.Context(), node); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, query := range []SeedQuery{
		{QualName: "app.DB.QueryContext"},
		{Text: "QueryContext"},
		{Text: "querycontext"},
		{Text: "app.DB.QueryContext", Package: "app"},
		{Text: "absent.DB.QueryContext"},
	} {
		t.Run(query.Text+query.QualName, func(t *testing.T) {
			policy := SeedResolvePolicy{AllowFuzzy: true, AllowTextIdentityLookup: true, MaxCandidates: 1}
			want, err := NewSeedResolver(snapshotOnlyReader{memory}).ResolveDetailed(t.Context(), query, policy)
			if err != nil {
				t.Fatal(err)
			}
			err = sqlite.WithContextReadSession(t.Context(), func(reader graph_store.ContextReader) error {
				structured := reader.(graph_store.ContextStructuredQueryReader)
				got, err := NewSeedResolver(noSnapshotReader{structured}).ResolveDetailed(t.Context(), query, policy)
				if err != nil {
					return err
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("got=%+v want=%+v", got, want)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := NewSeedResolver(sqlite).Resolve(canceled, SeedQuery{Text: "QueryContext"}, SeedResolvePolicy{}); err != context.Canceled {
		t.Fatalf("canceled query error=%v", err)
	}
}
