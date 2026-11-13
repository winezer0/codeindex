package projecthttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

type recentProjectStatus struct {
	Root   string `json:"root"`
	Status string `json:"status"`
}

// recentProjectStatuses inspects saved paths without opening or rebuilding indexes.
func (s *handler) recentProjectStatuses(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Roots []string `json:"roots"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	if err := decoder.Decode(&request); err != nil {
		httpapi.WriteError(w, http.StatusBadRequest, err)
		return
	}
	if len(request.Roots) > 100 {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New("too many recent projects"))
		return
	}
	results := make([]recentProjectStatus, 0, len(request.Roots))
	for _, root := range request.Roots {
		if strings.TrimSpace(root) == "" {
			httpapi.WriteError(w, http.StatusBadRequest, errors.New("project root is required"))
			return
		}
		status, err := inspectRecentProject(root)
		if err != nil {
			httpapi.WriteError(w, http.StatusInternalServerError, err)
			return
		}
		results = append(results, recentProjectStatus{Root: root, Status: status})
	}
	httpapi.WriteJSON(w, http.StatusOK, results)
}

// inspectRecentProject distinguishes missing roots from existing index files.
func inspectRecentProject(root string) (string, error) {
	info, err := os.Stat(root)
	if errors.Is(err, os.ErrNotExist) {
		return "deleted", nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect project path: %w", err)
	}
	if !info.IsDir() {
		return "deleted", nil
	}
	for _, includeTests := range []bool{false, true} {
		info, err := os.Stat(indexpath.Path(root, includeTests))
		if err == nil && info.Mode().IsRegular() {
			return "indexed", nil
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect project index: %w", err)
		}
	}
	return "unindexed", nil
}
