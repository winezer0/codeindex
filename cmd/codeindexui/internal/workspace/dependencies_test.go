package workspace

import (
	"log/slog"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	codequery "github.com/winezer0/codeindex/tools/queryserv"

	graphapp "github.com/winezer0/codeindex/projectindex"
	graphadapter "github.com/winezer0/codeindex/projectindex/adapter"
)

// testSnapshot returns the graph workspace owner.
func testSnapshot(state *State) (string, *graphapp.PreparedIndex, any) {
	state.mu.RLock()
	defer state.mu.RUnlock()
	return state.root, state.prepared, nil
}

// newTestWorkspaceState composes lifecycle tests with production index ports.
func newTestWorkspaceState(t *testing.T, loggers ...*slog.Logger) *State {
	t.Helper()
	projects, err := graphadapter.NewLocalProjectService()
	if err != nil {
		t.Fatal(err)
	}
	indexes, err := graphadapter.NewLocalLoader()
	if err != nil {
		t.Fatal(err)
	}
	return New(Dependencies{ProjectIndexes: projects, GraphIndexes: indexes, Logger: normalizeLogger(loggers...)})
}

// queryState owns a real native Session around an isolated in-memory graph.
func queryState(t *testing.T, graph *graph_memory.Graph) *State {
	t.Helper()
	root := t.TempDir()
	owner, err := codequery.NewSession(codequery.SessionConfig{Root: root, Source: graph})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(); err != nil {
			t.Error(err)
		}
	})
	return New(Dependencies{Initial: Connection{Root: root, Index: &graphapp.PreparedIndex{Queries: owner}}})
}
