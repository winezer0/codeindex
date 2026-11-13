// Package flowhttp serves endpoint discovery, flow searches, and flow graph views.
package flowhttp

import (
	"context"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

// Workspace pins a project across endpoint resolution, queries, and enhancement publication.
type Workspace interface {
	WithConnectionService(context.Context, func(*codequery.Service, workspace.ProjectView) error) error
	WithPreparedIndex(context.Context, func(*graphapp.PreparedIndex) error) error
	PinProjectQueries(context.Context) (context.Context, func(), error)
	Ready() bool
}

type handler struct{ state Workspace }

// Register mounts flow routes without acquiring or owning a separate query session.
func Register(mux *http.ServeMux, state Workspace) {
	s := &handler{state: state}
	s.registerRoutes(mux)
}

// registerRoutes binds this capability to the workbench API contract.
func (s *handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/codegraph/flow/callers", s.flowCallers)
	mux.HandleFunc("GET /api/codegraph/flow/callees", s.flowCallees)
	mux.HandleFunc("POST /api/codegraph/flow/anchors/resolve", s.resolveFlowAnchors)
	mux.HandleFunc("POST /api/codegraph/flow/search", s.flowSearch)
	mux.HandleFunc("GET /api/codegraph/graph/source-sink", s.sourceSinkGraph)
}
