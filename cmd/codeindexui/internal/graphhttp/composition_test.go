package graphhttp

import (
	"log/slog"
	"net/http"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/flowhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/projecthttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

// testState recovers the concrete test owner without widening production ports.
func testState(value any) *workspace.State { return value.(*workspace.State) }

// testConnection inspects ownership only inside regression tests.
func testConnection(value any) workspace.Connection { return httpfixture.Connection(testState(value)) }

// testSnapshot retains the test-only resource assertions.
func testSnapshot(value any) (string, *graphapp.PreparedIndex, any) {
	c := testConnection(value)
	return c.Root, c.Index, nil
}

// newTestDependencies assembles injectable services for HTTP tests.
func newTestDependencies(t testing.TB, loggers ...*slog.Logger) workspace.Dependencies {
	t.Helper()
	return httpfixture.Dependencies(t, loggers...)
}

// newTestWorkspaceState owns the lifecycle used by real index regression tests.
func newTestWorkspaceState(t *testing.T, loggers ...*slog.Logger) *workspace.State {
	t.Helper()
	return workspace.New(httpfixture.Dependencies(t, loggers...))
}

// testWorkspaceState transfers a prepared test connection into one workspace.
func testWorkspaceState(t testing.TB, initial workspace.Connection, configure ...func(*workspace.Dependencies)) *workspace.State {
	return httpfixture.State(t, initial, configure...)
}

// testMux composes capabilities for cross-boundary HTTP assertions.
func testMux(state *workspace.State) http.Handler {
	mux := http.NewServeMux()
	Register(mux, state)
	flowhttp.Register(mux, state)
	projecthttp.Register(mux, state)
	return mux
}

// webQueryServer binds one query owner to the capability under test.
func webQueryServer(t *testing.T, source graph_store.ContextReadSessionProvider) *handler {
	return webQueryServerWithRoot(t, source, t.TempDir())
}

// webQueryServerWithRoot binds graph and source assertions to one owner.
func webQueryServerWithRoot(t *testing.T, source graph_store.ContextReadSessionProvider, root string) *handler {
	t.Helper()
	return &handler{state: httpfixture.QueryState(t, source, root)}
}

// webQueryHandler composes routes around a test-owned public query session.
func webQueryHandler(t *testing.T, source graph_store.ContextReadSessionProvider) http.Handler {
	return testHandler(t, source)
}

// testHandler composes the real HTTP capabilities around a supplied fixture backend.
func testHandler(t testing.TB, source graph_store.ContextReadSessionProvider) http.Handler {
	return testHandlerWithRoot(t, source, t.TempDir())
}

// testHandlerWithRoot gives query and source operations the same fixture root.
func testHandlerWithRoot(t testing.TB, source graph_store.ContextReadSessionProvider, root string) http.Handler {
	return testMux(httpfixture.QueryState(t, source, root))
}

// newWorkspaceState builds a workspace for capability tests.
func newWorkspaceState(deps workspace.Dependencies) *workspace.State { return workspace.New(deps) }

// newTestServer composes test routes using capability-local dependencies.
func newTestServer(deps workspace.Dependencies) http.Handler { return testMux(workspace.New(deps)) }

// registerTestRoutes includes adjacent capabilities for integration assertions.
func (s *handler) registerTestRoutes(mux *http.ServeMux) {
	state := testState(s.state)
	Register(mux, state)
	flowhttp.Register(mux, state)
	projecthttp.Register(mux, state)
}

// serveProjectHTTP checks the project contract through its registered HTTP boundary.
func (s *handler) serveProjectHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	projecthttp.Register(mux, testState(s.state))
	mux.ServeHTTP(w, r)
}
