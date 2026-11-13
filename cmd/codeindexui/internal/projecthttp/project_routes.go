package projecthttp

import (
	"errors"
	"net/http"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	graphapp "github.com/winezer0/codeindex/projectindex"
)

type projectOpenRequest struct {
	Root             string                  `json:"root"`
	Action           workspace.IndexAction   `json:"action"`
	IncludeTestFiles bool                    `json:"include_test_files"`
	SemanticConfig   graphapp.SemanticConfig `json:"semantic_config"`
}

func (s *handler) startProjectTask(w http.ResponseWriter, r *http.Request) {
	var input projectOpenRequest
	if err := httpapi.DecodeJSONBody(w, r, &input); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	task, err := s.state.StartProjectTask(input.Root, input.Action, input.IncludeTestFiles, input.SemanticConfig)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, workspace.ErrProjectTaskActive) {
			status = http.StatusConflict
		}
		httpapi.WriteError(w, status, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusAccepted, task)
}

func (s *handler) closeProject(w http.ResponseWriter, r *http.Request) {
	if err := s.state.CloseProject(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, workspace.ErrProjectTaskActive) {
			status = http.StatusConflict
		}
		httpapi.WriteError(w, status, err)
		return
	}
	s.status(w, r)
}

func (s *handler) getProjectTask(w http.ResponseWriter, r *http.Request) {
	task, ok := s.state.ProjectTask(r.PathValue("id"))
	if !ok {
		httpapi.WriteError(w, http.StatusNotFound, errors.New("project task not found"))
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, task)
}

func (s *handler) cancelProjectTask(w http.ResponseWriter, r *http.Request) {
	task, ok := s.state.CancelProjectTask(r.PathValue("id"))
	if !ok {
		httpapi.WriteError(w, http.StatusNotFound, errors.New("project task not found"))
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, task)
}

func (s *handler) status(w http.ResponseWriter, r *http.Request) {
	task, hasTask := s.state.CurrentProjectTask()
	if !s.state.Metadata().Open {
		response := map[string]any{"ready": false}
		if hasTask {
			response["task"] = task
		}
		httpapi.WriteJSON(w, http.StatusOK, response)
		return
	}
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	var response map[string]any
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		stats, err := service.QueryStatistics(queryContext, toolscontract.StatsQuery{})
		if err != nil {
			return err
		}
		response = map[string]any{"ready": true, "root": connection.Root, "stats": stats,
			"include_test_files": connection.IncludeTestFiles}
		response["index_preparation"] = connection.Preparation
		if stats.IndexedAt != nil {
			response["indexed_at"] = stats.IndexedAt
		}
		if size, ok := databaseSize(connection.DBPath); ok {
			response["database_size"] = size
		}
		return nil
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	if hasTask {
		response["task"] = task
	}
	httpapi.WriteJSON(w, http.StatusOK, response)
}

func (s *handler) codeindexProjects(w http.ResponseWriter, r *http.Request) {
	if !s.state.Metadata().Open {
		httpapi.WriteJSON(w, http.StatusOK, []toolscontract.IndexedProject{})
		return
	}
	var projects []toolscontract.IndexedProject
	err := s.state.WithConnectionService(r.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
		result, err := service.QueryProjects(r.Context(), toolscontract.ProjectCatalogRequest{})
		projects = result.Projects
		return err
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, projects)
}
