// Package projecthttp serves project preparation, status, and workspace scans.
package projecthttp

import (
	"context"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

// Workspace exposes project operations while retaining resource ownership in the workspace.
type Workspace interface {
	StartProjectTask(string, workspace.IndexAction, bool, graphapp.SemanticConfig) (workspace.ProjectTaskStatus, error)
	ProjectTask(string) (workspace.ProjectTaskStatus, bool)
	CancelProjectTask(string) (workspace.ProjectTaskStatus, bool)
	CurrentProjectTask() (workspace.ProjectTaskStatus, bool)
	CloseProject() error
	Metadata() workspace.ProjectView
	WithConnectionService(context.Context, func(*codequery.Service, workspace.ProjectView) error) error
}

type handler struct{ state Workspace }

// Register mounts project routes without constructing lifecycle services.
func Register(mux *http.ServeMux, state Workspace) {
	s := &handler{state: state}
	s.registerRoutes(mux)
}

// registerRoutes binds this capability to the workbench API contract.
func (s *handler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/codegraph/project/close", s.closeProject)
	mux.HandleFunc("POST /api/codegraph/project/statuses", s.recentProjectStatuses)
	mux.HandleFunc("POST /api/codegraph/project/tasks", s.startProjectTask)
	mux.HandleFunc("GET /api/codegraph/project/tasks/{id}", s.getProjectTask)
	mux.HandleFunc("POST /api/codegraph/project/tasks/{id}/cancel", s.cancelProjectTask)
	mux.HandleFunc("GET "+projectBrowseEndpoint, s.browseProjectPath)
	mux.HandleFunc("GET /api/codegraph/codeindex/projects", s.codeindexProjects)
	mux.HandleFunc("GET /api/codegraph/status", s.status)
}
