package valueflow_test

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/queryserv"
)

// preparationQueries gives a fixture one native owner while its caller retains backend closure.
func preparationQueries(t testing.TB, source graph_store.ContextReadSessionProvider, root string) *queryserv.Session {
	t.Helper()
	queries, err := queryserv.NewSession(queryserv.SessionConfig{Root: root, Source: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := queries.Close(); err != nil {
			t.Error(err)
		}
	})
	return queries
}
