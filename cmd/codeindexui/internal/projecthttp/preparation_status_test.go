package projecthttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	graphdomain "github.com/winezer0/codeindex/projectindex/domain"
)

// TestStatusPreparationDiagnostics distinguishes unknown reused-index coverage from observed build loss.
func TestStatusPreparationDiagnostics(t *testing.T) {
	for _, test := range []struct {
		name        string
		diagnostics *graphdomain.PreparationDiagnostics
	}{
		{name: "unknown"},
		{name: "complete", diagnostics: &graphdomain.PreparationDiagnostics{}},
		{name: "partial", diagnostics: &graphdomain.PreparationDiagnostics{
			FailedFiles: []string{"bad.go"}, QuarantinedFiles: 2, SkippedFiles: 3,
			Errors: []graphdomain.PreparationError{{FilePath: "bad.go", Error: "parser failed"}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			diagnostics := test.diagnostics
			server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: graph_memory.New()})
			testConnection(server.state).Index.Preparation = diagnostics
			response := httptest.NewRecorder()
			server.status(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/status", nil))
			var result struct {
				Preparation *graphdomain.PreparationDiagnostics `json:"index_preparation"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || !reflect.DeepEqual(result.Preparation, diagnostics) {
				t.Fatalf("status=%d diagnostics=%+v want=%+v body=%s", response.Code, result.Preparation, diagnostics, response.Body.String())
			}
		})
	}
}
