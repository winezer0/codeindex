package main

import (
	"context"
	"log/slog"
	"net/http"
	"testing"

	"github.com/winezer0/codeindex/projectindex"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/flowhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphhttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/projecthttp"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type Dependencies = workspace.Dependencies
type Server struct{ state *workspace.State }

// registerRoutes composes the production graph HTTP boundaries for integration assertions.
func (s *Server) registerRoutes(mux *http.ServeMux) {
	projecthttp.Register(mux, s.state)
	graphhttp.Register(mux, s.state)
	flowhttp.Register(mux, s.state)
}

// ServeHTTP routes test traffic through real registered handlers.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	s.registerRoutes(mux)
	mux.ServeHTTP(w, r)
}

// Shutdown releases the native test owner.
func (s *Server) Shutdown(ctx context.Context) error { return s.state.Shutdown(ctx) }

// NewServer injects fixture ports into the production capabilities.
func NewServer(deps Dependencies) *Server { return &Server{state: workspace.New(deps)} }

// newTestDependencies composes native fixture index services.
func newTestDependencies(t testing.TB, loggers ...*slog.Logger) Dependencies {
	return httpfixture.Dependencies(t, loggers...)
}

// newTestWorkspaceState creates a native graph owner.
func newTestWorkspaceState(t *testing.T) *workspace.State {
	return workspace.New(newTestDependencies(t))
}

// testWorkspaceState transfers a fixture owner with optional injection.
func testWorkspaceState(t testing.TB, initial workspace.Connection, configure ...func(*workspace.Dependencies)) *workspace.State {
	return httpfixture.State(t, initial, configure...)
}

// testConnection returns fixture metadata without exposing runtime state.
func testConnection(value any) workspace.Connection {
	return httpfixture.Connection(value.(*workspace.State))
}

// testSnapshot returns the native owner for cleanup assertions.
func testSnapshot(value any) (string, *projectindex.PreparedIndex, any) {
	c := testConnection(value)
	return c.Root, c.Index, nil
}
