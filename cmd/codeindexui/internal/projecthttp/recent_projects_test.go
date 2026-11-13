package projecthttp

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/projectindex/indexpath"
)

// TestRecentProjectStatuses covers the three labels and read-only HTTP inspection.
func TestRecentProjectStatuses(t *testing.T) {
	for _, test := range []struct {
		name, index, want string
		missing           bool
	}{
		{name: "ordinary index", index: indexpath.DefaultFileName, want: "indexed"},
		{name: "test-inclusive index", index: indexpath.IncludeTestsFileName, want: "indexed"},
		{name: "no index", want: "unindexed"},
		{name: "missing project", missing: true, want: "deleted"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if test.missing {
				root = filepath.Join(root, "missing")
			}
			if test.index != "" {
				if err := os.WriteFile(filepath.Join(root, test.index), []byte("existing index"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			body, err := json.Marshal(map[string]any{"roots": []string{root}})
			if err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			newTestServer(newTestDependencies(t)).ServeHTTP(response, httptest.NewRequest("POST", "/api/codegraph/project/statuses", strings.NewReader(string(body))))
			want, err := json.Marshal([]recentProjectStatus{{Root: root, Status: test.want}})
			if err != nil {
				t.Fatal(err)
			}
			if response.Code != 200 || strings.TrimSpace(response.Body.String()) != string(want) {
				t.Fatalf("got %d %s; want %s", response.Code, response.Body.String(), want)
			}
			if test.index != "" {
				data, err := os.ReadFile(filepath.Join(root, test.index))
				if err != nil || string(data) != "existing index" {
					t.Fatalf("index changed: %q %v", data, err)
				}
			}
		})
	}
}

// TestRecentProjectStatusValidation rejects invalid requests and reports inspection failures.
func TestRecentProjectStatusValidation(t *testing.T) {
	for _, test := range []struct {
		body string
		code int
	}{
		{`{`, 400}, {`{"roots":[""]}`, 400}, {`{"roots":["\u0000"]}`, 500}, {`{"roots":[]}`, 200},
		{`{"roots":[` + strings.TrimSuffix(strings.Repeat(`"path",`, 101), ",") + `]}`, 400},
	} {
		t.Run(test.body, func(t *testing.T) {
			response := httptest.NewRecorder()
			newTestServer(newTestDependencies(t)).ServeHTTP(response, httptest.NewRequest("POST", "/api/codegraph/project/statuses", strings.NewReader(test.body)))
			if response.Code != test.code {
				t.Fatalf("got %d %s; want %d", response.Code, response.Body.String(), test.code)
			}
		})
	}
}
