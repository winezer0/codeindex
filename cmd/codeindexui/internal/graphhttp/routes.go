// Package graphhttp serves graph catalogs, symbols, source files, and graph views.
package graphhttp

import (
	"context"
	"log/slog"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// Workspace borrows graph queries and identity without owning project resources.
type Workspace interface {
	WithConnectionService(context.Context, func(*codequery.Service, workspace.ProjectView) error) error
	Metadata() workspace.ProjectView
	Ready() bool
	Logger() *slog.Logger
}

type handler struct{ state Workspace }

// projectionReader exposes only the native query needed by graph sampling.
type projectionReader interface {
	QueryFlowNeighborhood(context.Context, toolscontract.FlowNeighborhoodRequest) (toolscontract.FlowNeighborhoodResult, error)
}

// Register mounts graph routes using one borrowed project workspace.
func Register(mux *http.ServeMux, state Workspace) {
	s := &handler{state: state}
	s.registerRoutes(mux)
}

// registerRoutes binds this capability to the workbench API contract.
func (s *handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/codegraph/packages", s.packageOptions)
	mux.HandleFunc("GET /api/codegraph/stats", s.stats)
	mux.HandleFunc("GET /api/codegraph/nodes", s.nodeInfo)
	mux.HandleFunc("GET /api/codegraph/entrypoints", s.entrypointInfo)
	mux.HandleFunc("GET /api/codegraph/edges", s.edgeInfo)
	mux.HandleFunc("GET /api/codegraph/unrs", s.unrsInfo)
	mux.HandleFunc("GET /api/codegraph/search", s.search)
	mux.HandleFunc("GET /api/codegraph/symbol/{id}", s.symbolByID)
	mux.HandleFunc("GET /api/codegraph/call-targets", s.callTargets)
	mux.HandleFunc("GET /api/codegraph/graph/all", s.allGraph)
	mux.HandleFunc("GET /api/codegraph/graph/options", s.graphOptions)
	mux.HandleFunc("GET /api/codegraph/files", s.files)
	mux.HandleFunc("GET /api/codegraph/imports", s.importBindings)
	mux.HandleFunc("GET /api/codegraph/imports/all", s.importBindingInfo)
	mux.HandleFunc("GET /api/codegraph/source", s.source)
	mux.HandleFunc("GET /api/codegraph/contracts/relations", s.contractRelations)
	mux.HandleFunc("GET /api/codegraph/hotspots", s.hotspots)
}
