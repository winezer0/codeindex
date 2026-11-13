package projecthttp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

type lifecycleBoundary struct {
	Workspace
	closeErr error
	found    bool
}

// CloseProject returns the configured lifecycle error.
func (s lifecycleBoundary) CloseProject() error { return s.closeErr }

// CancelProjectTask returns a deterministic task ownership result.
func (s lifecycleBoundary) CancelProjectTask(string) (workspace.ProjectTaskStatus, bool) {
	return workspace.ProjectTaskStatus{}, s.found
}

// TestLifecycleRouteErrors keeps task and connection ownership failures visible over HTTP.
func TestLifecycleRouteErrors(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		closeErr   error
		found      bool
		status     int
	}{
		{"closed", "/api/codegraph/project/close", nil, false, 200},
		{"active task", "/api/codegraph/project/close", workspace.ErrProjectTaskActive, false, 409},
		{"close failure", "/api/codegraph/project/close", errors.New("close failure"), false, 500},
		{"cancel missing", "/api/codegraph/project/tasks/missing/cancel", nil, false, 404},
		{"cancel owned", "/api/codegraph/project/tasks/owned/cancel", nil, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := newTestWorkspaceState(t)
			t.Cleanup(func() {
				if err := state.CloseProject(); err != nil {
					t.Error(err)
				}
			})
			mux := http.NewServeMux()
			Register(mux, lifecycleBoundary{Workspace: state, closeErr: tc.closeErr, found: tc.found})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("POST", tc.path, nil))
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
		})
	}
}
