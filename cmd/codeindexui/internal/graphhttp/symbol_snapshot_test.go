package graphhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

type symbolSnapshotSource struct {
	httpfixture.WebCatalogSource
	leases int
}

// WithContextReadSession counts actual native leases used by one HTTP response.
func (s *symbolSnapshotSource) WithContextReadSession(ctx context.Context, query func(graph_store.ContextReader) error) error {
	s.leases++
	return s.WebCatalogSource.WithContextReadSession(ctx, query)
}

// TestSymbolResponseUsesOneSnapshot covers graph, type, data-flow and source reads together.
func TestSymbolResponseUsesOneSnapshot(t *testing.T) {
	graph := graph_memory.New()
	for _, id := range []string{"caller", "root", "callee"} {
		if err := graph.AddNodeContext(t.Context(), &basetypes.Node{ID: id, Name: id, Kind: basetypes.KindFunction,
			FilePath: "main.go", StartLine: 1, EndLine: 1,
			Meta: map[string]any{basetypes.MetaSignature: "func " + id + "()", basetypes.MetaDoc: "symbol documentation"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range []*basetypes.Edge{
		{From: "caller", To: "root", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, SourceCol: 3},
		{From: "root", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1, SourceCol: 7},
		{From: "root", To: "callee", Kind: basetypes.EdgeValueFlow, SourceFile: "main.go", Line: 1, SourceCol: 11},
	} {
		if err := graph.AddEdgeContext(t.Context(), edge); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	const sourceText = "func root() {}"
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(sourceText), 0o600); err != nil {
		t.Fatal(err)
	}
	source := &symbolSnapshotSource{WebCatalogSource: httpfixture.WebCatalogSource{Reader: graph}}
	server := webQueryServerWithRoot(t, source, root)
	response := httptest.NewRecorder()
	server.writeSymbol(response, httptest.NewRequest(http.MethodGet, "/api/codegraph/symbol/root?include_dataflow=true", nil), "root", 1, true)
	var body struct {
		Node struct {
			toolscontract.NodeInfo
			Signature string `json:"signature"`
			Doc       string `json:"doc"`
		} `json:"node"`
		Snapshot string            `json:"snapshot_identity"`
		Dataflow string            `json:"dataflow_snapshot_identity"`
		Callers  symbolFlowSummary `json:"caller_flow"`
		Callees  symbolFlowSummary `json:"callee_flow"`
		Code     string            `json:"code"`
		Errors   []string          `json:"errors"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || source.leases != 1 || body.Node.ID != "root" || body.Code != sourceText || len(body.Errors) != 0 {
		t.Fatalf("status=%d leases=%d body=%s", response.Code, source.leases, response.Body.String())
	}
	if body.Node.Signature != "func root()" || body.Node.Doc != "symbol documentation" {
		t.Fatalf("display metadata lost: %+v", body.Node)
	}
	if body.Snapshot == "" || body.Snapshot != body.Dataflow || body.Snapshot != body.Callers.SnapshotIdentity || body.Snapshot != body.Callees.SnapshotIdentity {
		t.Fatalf("mixed snapshots: %+v", body)
	}
	for _, result := range []symbolFlowSummary{body.Callers, body.Callees} {
		if len(result.Roots) != 1 || result.Roots[0].RootID != "root" || result.Roots[0].State != toolscontract.FlowRootFound {
			t.Fatalf("root state lost: %+v", result.Roots)
		}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"caller_flow", "callee_flow"} {
		var summary map[string]json.RawMessage
		if err := json.Unmarshal(fields[name], &summary); err != nil {
			t.Fatal(err)
		}
		for _, duplicate := range []string{"nodes", "edges", "paths"} {
			if _, found := summary[duplicate]; found {
				t.Fatalf("duplicate display evidence %q in %s", duplicate, fields[name])
			}
		}
	}
}

// TestSymbolFlowSummaryRetainsBoundaries preserves native uncertainty independently of display edges.
func TestSymbolFlowSummaryRetainsBoundaries(t *testing.T) {
	for _, test := range []struct {
		name       string
		reasons    []string
		wantReason string
	}{
		{name: "primary reason fallback", wantReason: toolscontract.TruncationReasonLimit},
		{name: "explicit reasons", reasons: []string{toolscontract.TruncationReasonMaxDepth}, wantReason: toolscontract.TruncationReasonMaxDepth},
	} {
		t.Run(test.name, func(t *testing.T) {
			lower := 2
			flow := toolscontract.FlowNeighborhoodResult{
				FlowEvidence: toolscontract.FlowEvidence{SnapshotIdentity: "snapshot", Profile: basetypes.FlowCall,
					Truncated: true, TruncationReason: toolscontract.TruncationReasonLimit, TruncationReasons: test.reasons,
					TruncationDepth: 3, ScannedNodes: 4, ScannedEdges: 5, LowerBound: &lower,
					Budget: toolscontract.FlowQueryBudget{MaxDepth: 3, MaxEdges: 5}, Stats: toolscontract.FlowQueryStats{VisitedStates: 6},
					Gaps:           []toolscontract.Gap{{ID: "gap", Code: "diagnostic"}},
					PotentialPaths: []toolscontract.PotentialPath{{ID: "boundary", PrefixNodes: []string{"root"}}}},
				Direction: toolscontract.FlowDirectionReverse,
				Roots: []toolscontract.FlowRootResult{{RootID: "root", State: toolscontract.FlowRootIncomplete,
					PathIDs: []string{"path"}, EdgeIDs: []string{"edge"}, GapIDs: []string{"gap"}, BoundaryIDs: []string{"boundary"}}},
			}
			got := summarizeSymbolFlow(flow)
			want := symbolFlowSummary{SnapshotIdentity: "snapshot", Profile: basetypes.FlowCall, Direction: toolscontract.FlowDirectionReverse,
				Budget: toolscontract.FlowQueryBudget{MaxDepth: 3, MaxEdges: 5}, Stats: toolscontract.FlowQueryStats{VisitedStates: 6}, LowerBound: &lower,
				Truncation:     toolscontract.QueryTruncation{Truncated: true, Reasons: []string{test.wantReason}, ScannedNodes: 4, ScannedEdges: 5, Depth: 3},
				Gaps:           []toolscontract.Gap{{ID: "gap", Code: "diagnostic"}},
				PotentialPaths: []toolscontract.PotentialPath{{ID: "boundary", PrefixNodes: []string{"root"}}},
				Roots:          []symbolFlowRoot{{RootID: "root", State: toolscontract.FlowRootIncomplete, GapIDs: []string{"gap"}, BoundaryIDs: []string{"boundary"}}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("native diagnostics=%+v want=%+v", got, want)
			}
		})
	}
}

// TestCallTargetsFiltersOccurrences verifies same-line calls and incomplete results.
func TestCallTargetsFiltersOccurrences(t *testing.T) {
	nodes := []toolscontract.NodeInfo{
		{ID: "first", FilePath: "other.go", StartLine: 2},
		{ID: "second", FilePath: "another.go", StartLine: 5},
	}
	edges := []toolscontract.EdgeInfo{
		{To: "first", SourceFile: "main.go", Line: 9, SourceCol: 3},
		{To: "second", SourceFile: "main.go", Line: 9, SourceCol: 15},
		{To: "missing", SourceFile: "main.go", Line: 14, SourceCol: 1},
	}
	for _, tc := range []struct {
		name         string
		line, column int
		truncated    bool
		state        string
		targets      int
	}{
		{"same line", 9, 0, false, callTargetAmbiguous, 2},
		{"exact column", 9, 15, false, callTargetUnique, 1},
		{"missing declaration", 14, 0, false, callTargetUnresolved, 0},
		{"truncated lookup", 9, 3, true, callTargetIncomplete, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := describeCallTargets(callEdgesAt(edges, callLocation{File: "main.go", Line: tc.line, Column: tc.column}), nodes, tc.truncated)
			if got.State != tc.state || len(got.Targets) != tc.targets {
				t.Fatalf("got %+v, want %s with %d targets", got, tc.state, tc.targets)
			}
			if tc.column == 15 && got.Targets[0].Definition.File != "another.go" {
				t.Fatalf("unexpected target at column 15: %+v", got.Targets[0])
			}
		})
	}
}
