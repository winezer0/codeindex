package graphhttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

// TestSymbolLocalDataFlowRetainsNativeEvidence checks public-query to HTTP evidence and bounded loss.
func TestSymbolLocalDataFlowRetainsNativeEvidence(t *testing.T) {
	for _, count := range []int{0, 1, toolscontract.DefaultSymbolCandidateLimit + 1} {
		t.Run(fmt.Sprintf("edges_%d", count), func(t *testing.T) {
			graph := graph_memory.New()
			nodes := []*basetypes.Node{{ID: "root", Kind: basetypes.KindFunction}}
			edges := make([]*basetypes.Edge, 0, count)
			for index := range count {
				id := fmt.Sprintf("target-%03d", index)
				nodes = append(nodes, &basetypes.Node{ID: id, Kind: basetypes.KindLocal})
				edges = append(edges, &basetypes.Edge{From: "root", To: id, Kind: basetypes.EdgeValueFlow,
					SourceFile: "main.go", Line: index + 1, SourceCol: 3,
					Meta: map[string]any{basetypes.MetaCallSiteID: "site", basetypes.MetaArgIndex: 1}})
			}
			if err := graph.AddBatchContext(t.Context(), nodes, edges); err != nil {
				t.Fatal(err)
			}
			server := webQueryServer(t, httpfixture.WebCatalogSource{Reader: graph})
			var want toolscontract.LocalDataFlowResult
			if err := testConnection(server.state).Index.Queries.WithService(t.Context(), func(service *codequery.Service) error {
				var err error
				want, err = service.QueryLocalDataFlow(t.Context(), toolscontract.LocalDataFlowRequest{NodeID: "root", MaxEdges: toolscontract.DefaultSymbolCandidateLimit})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			server.writeSymbol(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/symbol/root?include_dataflow=true", nil), "root", 1, true)
			var body struct {
				Edges      []toolscontract.EdgeInfo      `json:"dataflow"`
				Truncation toolscontract.QueryTruncation `json:"dataflow_truncation"`
				Snapshot   string                        `json:"dataflow_snapshot_identity"`
				Errors     []string                      `json:"errors"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			// JSON normalizes arbitrary metadata numbers; compare the complete wire projection.
			var wireWant toolscontract.LocalDataFlowResult
			encoded, err := json.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(encoded, &wireWant); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusOK || body.Snapshot == "" || body.Snapshot != want.SnapshotIdentity || !reflect.DeepEqual(body.Edges, wireWant.Edges) || !reflect.DeepEqual(body.Truncation, want.Truncation) {
				t.Fatalf("HTTP=%d %s want=%s", response.Code, response.Body.String(), encoded)
			}
			if body.Truncation.Truncated != (count > toolscontract.DefaultSymbolCandidateLimit) || slices.Contains(body.Errors, localDataFlowIncompleteMessage) != body.Truncation.Truncated {
				t.Fatalf("local completeness lost: %s", response.Body.String())
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			var edgeFields []map[string]json.RawMessage
			if err := json.Unmarshal(fields["dataflow"], &edgeFields); err != nil {
				t.Fatal(err)
			}
			for _, edge := range edgeFields {
				if _, exists := edge["confidence"]; !exists {
					t.Fatalf("display confidence missing: %s", fields["dataflow"])
				}
			}
		})
	}
}

// TestSymbolSourceUsesPublicOwner preserves source ranges, errors and bounded excerpts.
func TestSymbolSourceUsesPublicOwner(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(strings.Repeat("line\n", 2000)), 0o600); err != nil {
		t.Fatal(err)
	}
	server := webQueryServerWithRoot(t, httpfixture.WebCatalogSource{Reader: graph_memory.New()}, root)
	for _, tc := range []struct {
		name, file string
		start, end int
		wantLines  int
		wantError  bool
	}{
		{"complete", "main.go", 3, 5, 3, false},
		{"preview", "main.go", 3, 0, symbolSourcePreviewLines, false},
		{"bounded", "main.go", 1, 2000, 0, true},
		{"missing", "missing.go", 1, 5, 0, true},
		{"outside", "../outside.go", 1, 5, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var result toolscontract.ReadFileResult
			err := server.state.WithConnectionService(t.Context(), func(service *codequery.Service, connection workspace.ProjectView) error {
				var readErr error
				result, readErr = readSymbolSource(t.Context(), service, toolscontract.NodeInfo{FilePath: tc.file, StartLine: tc.start, EndLine: tc.end})
				return readErr
			})
			if (err != nil) != tc.wantError {
				t.Fatalf("result=%+v error=%v", result, err)
			}
			if tc.wantLines > 0 && (result.StartLine != tc.start || result.EndLine != tc.start+tc.wantLines-1 || result.Content != strings.TrimSuffix(strings.Repeat("line\n", tc.wantLines), "\n")) {
				t.Fatalf("wrong source range: %+v", result)
			}
			if tc.name == "bounded" && (err.Error() != symbolSourceIncompleteMessage || result.Content == "" || result.EndLine >= result.TargetEndLine) {
				t.Fatalf("missing partial source diagnostics: %+v %v", result, err)
			}
		})
	}
}

// TestNativeGraphEdgeViewZeroConfidence retains explicit zero and native state evidence.
func TestNativeGraphEdgeViewZeroConfidence(t *testing.T) {
	edge := toolscontract.EdgeInfo{From: "a", To: "b", Kind: basetypes.EdgeValueFlow, ResolutionState: string(basetypes.QueryStateUnresolved)}
	encoded, err := json.Marshal(graphview.NativeEdges([]toolscontract.EdgeInfo{edge}))
	if err != nil {
		t.Fatal(err)
	}
	var fields []map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 1 || string(fields[0]["confidence"]) != "0" || string(fields[0]["resolution_state"]) != `"unresolved"` {
		t.Fatalf("zero confidence or native state lost: %s", encoded)
	}
}
