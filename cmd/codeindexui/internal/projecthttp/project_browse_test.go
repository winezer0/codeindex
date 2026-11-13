package projecthttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/filebrowser"
)

func TestProjectBrowseListsDirectoryAndDatabaseEntries(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"codeindex.sqlite", "codeindex.with-tests.sqlite", "other.sqlite"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name string
		kind string
		want []string
	}{
		{name: "directory", kind: projectBrowseKindDirectory, want: []string{"src"}},
		{name: "database", kind: projectBrowseKindDatabase, want: []string{"src", "codeindex.sqlite", "codeindex.with-tests.sqlite"}},
		{name: "file", kind: projectBrowseKindFile, want: []string{"src", "codeindex.sqlite", "codeindex.with-tests.sqlite", "other.sqlite"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, projectBrowseEndpoint+"?kind="+test.kind+"&path="+url.QueryEscape(root), nil)
			response := httptest.NewRecorder()
			newTestServer(newTestDependencies(t)).ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
			var listing filebrowser.Listing
			if err := json.Unmarshal(response.Body.Bytes(), &listing); err != nil {
				t.Fatal(err)
			}
			if got := entryNames(listing.Entries); !equalStrings(got, test.want) {
				t.Fatalf("entries = %v, want %v", got, test.want)
			}
			if listing.Path != root {
				t.Fatalf("path = %q, want %q", listing.Path, root)
			}
		})
	}
}

func TestProjectBrowseValidationAndInitialLocations(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
	}{
		{name: "invalid kind", query: "kind=unknown", wantStatus: http.StatusBadRequest},
		{name: "missing path uses locations", query: "kind=directory", wantStatus: http.StatusOK},
		{name: "not a directory", query: "kind=directory&path=" + url.QueryEscape(filepath.Join(t.TempDir(), "missing")), wantStatus: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, projectBrowseEndpoint+"?"+test.query, nil)
			response := httptest.NewRecorder()
			newTestServer(newTestDependencies(t)).ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestProjectBrowseDatabaseFilePathUsesContainingDirectory(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "codeindex.sqlite")
	if err := os.WriteFile(database, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, projectBrowseEndpoint+"?kind="+projectBrowseKindDatabase+"&path="+url.QueryEscape(database), nil)
	response := httptest.NewRecorder()
	newTestServer(newTestDependencies(t)).ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var listing filebrowser.Listing
	if err := json.Unmarshal(response.Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	if listing.Path != root {
		t.Fatalf("path = %q, want containing directory %q", listing.Path, root)
	}
}

func entryNames(entries []filebrowser.Entry) []string {
	names := make([]string, len(entries))
	for index, entry := range entries {
		names[index] = entry.Name
	}
	return names
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
