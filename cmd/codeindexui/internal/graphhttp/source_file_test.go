package graphhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// TestSourceFilePublicOwnerBoundaries preserves HTTP source ranges and native owner failures.
func TestSourceFilePublicOwnerBoundaries(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"main.go": "one\r\ntwo\r\n", "empty.go": "", "blank.go": "one\n\n"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, path string
		status     int
		want       []sourceLine
	}{
		{"CRLF", "/api/codegraph/source?file=main.go&line=2&context=1", http.StatusOK, []sourceLine{{Number: 1, Text: "one"}, {Number: 2, Text: "two", Target: true}}},
		{"blank physical line", "/api/codegraph/source?file=blank.go&line=2&context=0", http.StatusOK, []sourceLine{{Number: 2, Text: "", Target: true}}},
		{"terminal delimiter", "/api/codegraph/source?file=main.go&line=3", http.StatusRequestedRangeNotSatisfiable, nil},
		{"empty", "/api/codegraph/source?file=empty.go&line=1", http.StatusRequestedRangeNotSatisfiable, nil},
		{"outside range", "/api/codegraph/source?file=main.go&line=10", http.StatusRequestedRangeNotSatisfiable, nil},
		{"invalid", "/api/codegraph/source?file=main.go&line=0", http.StatusBadRequest, nil},
		{"outside project", "/api/codegraph/source?file=../other.go&line=1", http.StatusBadRequest, nil},
		{"missing", "/api/codegraph/source?file=missing.go&line=1", http.StatusNotFound, nil},
		{"no project", "/api/codegraph/source?file=main.go&line=1", http.StatusConflict, nil},
		{"no owner", "/api/codegraph/source?file=main.go&line=1", http.StatusServiceUnavailable, nil},
		{"closed owner", "/api/codegraph/source?file=main.go&line=1", http.StatusServiceUnavailable, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := webQueryServerWithRoot(t, &httpfixture.RouteProvider{}, root)
			if tc.name == "no project" {
				server.state = testWorkspaceState(t, workspace.Connection{})
			}
			if tc.name == "no owner" {
				server.state = testWorkspaceState(t, workspace.Connection{Root: root})
			}
			if tc.name == "closed owner" {
				if err := testConnection(server.state).Index.Queries.Close(); err != nil {
					t.Fatal(err)
				}
			}
			response := httptest.NewRecorder()
			server.sourceFile(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != tc.status {
				t.Fatalf("source HTTP=%d %s want=%d", response.Code, response.Body.String(), tc.status)
			}
			if tc.status == http.StatusOK {
				var body sourceResponse
				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(body.Lines, tc.want) {
					t.Fatalf("source=%+v want=%+v", body, tc.want)
				}
			}
		})
	}
}
