package pathmatch

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestAnnotationOriginScore retains the former path-score boundaries with explicit provenance checks.
func TestAnnotationOriginScore(t *testing.T) {
	for _, test := range []struct {
		name   string
		edges  []*toolscontract.EdgeInfo
		origin string
		want   float64
		count  int
	}{
		{name: "empty_path"},
		{name: "nil_edge", edges: []*toolscontract.EdgeInfo{nil}},
		{name: "perfect_origin", edges: []*toolscontract.EdgeInfo{{Origin: basetypes.OriginLSPResolved}}, origin: basetypes.OriginLSPResolved, want: 1, count: 1},
		{name: "missing_origin", edges: []*toolscontract.EdgeInfo{{}}, count: 1},
		{name: "unknown_origin", edges: []*toolscontract.EdgeInfo{{Origin: basetypes.OriginUnknown}}, origin: basetypes.OriginUnknown, count: 1},
		{name: "missing_before_strong", edges: []*toolscontract.EdgeInfo{{}, {Origin: basetypes.OriginLSPResolved}}, count: 2},
		{name: "missing_after_strong", edges: []*toolscontract.EdgeInfo{{Origin: basetypes.OriginLSPResolved}, {}}, count: 2},
		{name: "weakest_origin", edges: []*toolscontract.EdgeInfo{{Origin: basetypes.OriginLSPResolved}, {Origin: basetypes.OriginASTResolved}, {Origin: basetypes.OriginASTInferred}}, origin: basetypes.OriginASTInferred, want: basetypes.OriginScore(basetypes.OriginASTInferred), count: 3},
		{name: "ast_origin", edges: []*toolscontract.EdgeInfo{{Origin: basetypes.OriginLSPResolved}, {Origin: basetypes.OriginASTResolved}}, origin: basetypes.OriginASTResolved, want: basetypes.OriginScore(basetypes.OriginASTResolved), count: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			actual := AnnotatePath(AnnotationRequest{Edges: test.edges})
			expected := Annotation{Confidence: test.want, Weakest: test.want, EdgeCount: test.count, MinOrigin: test.origin, ResolutionState: basetypes.QueryStateResolved}
			if !reflect.DeepEqual(actual, expected) {
				t.Fatalf("annotation=%#v; want=%#v", actual, expected)
			}
		})
	}
}

// TestAnnotationStatePrecedence preserves every edge state after potential evidence is encountered.
func TestAnnotationStatePrecedence(t *testing.T) {
	for _, test := range []struct {
		name   string
		states []basetypes.QueryResolutionState
		want   basetypes.QueryResolutionState
	}{
		{name: "unspecified", states: []basetypes.QueryResolutionState{""}, want: basetypes.QueryStateResolved},
		{name: "resolved", states: []basetypes.QueryResolutionState{basetypes.QueryStateResolved}, want: basetypes.QueryStateResolved},
		{name: "unresolved", states: []basetypes.QueryResolutionState{basetypes.QueryStateUnresolved, basetypes.QueryStateResolved}, want: basetypes.QueryStateUnresolved},
		{name: "potential_after_unknown", states: []basetypes.QueryResolutionState{basetypes.QueryStateUnresolved, basetypes.QueryStatePotential}, want: basetypes.QueryStatePotential},
		{name: "potential_before_unknown", states: []basetypes.QueryResolutionState{basetypes.QueryStatePotential, basetypes.QueryStateUnresolved}, want: basetypes.QueryStatePotential},
	} {
		t.Run(test.name, func(t *testing.T) {
			var edges []*toolscontract.EdgeInfo
			for _, state := range test.states {
				edges = append(edges, &toolscontract.EdgeInfo{ResolutionState: string(state)})
			}
			if actual := AnnotatePath(AnnotationRequest{Edges: edges}); actual.ResolutionState != test.want {
				t.Fatalf("state=%s; want=%s", actual.ResolutionState, test.want)
			}
		})
	}
}

// TestAnnotationNameFilters moves the former sanitizer/gadget assertions to their unique native owner.
func TestAnnotationNameFilters(t *testing.T) {
	nodes := map[string]*toolscontract.NodeInfo{
		"source": {ID: "source", Name: "Sanitize", QualName: "app.Sanitize"},
		"target": {ID: "target", Name: "Exec", QualName: "os.Exec"},
	}
	edges := []*toolscontract.EdgeInfo{{From: "source", To: "target"}, {From: "source", To: "target"}, {From: "missing", To: "target"}}
	for _, test := range []struct {
		name                string
		sanitizers, gadgets []string
		wantSanitized       bool
		wantGadgets         []string
	}{
		{name: "unconfigured"},
		{name: "source_and_target", sanitizers: []string{"Sanitize"}, gadgets: []string{"Exec", "Sanitize"}, wantSanitized: true, wantGadgets: []string{"Sanitize", "Exec"}},
		{name: "qualified_target", sanitizers: []string{"os.Exec"}, gadgets: []string{"os.Exec"}, wantSanitized: true, wantGadgets: []string{"Exec"}},
		{name: "nonmatching", sanitizers: []string{"Other"}, gadgets: []string{"Other"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			actual := AnnotatePath(AnnotationRequest{Edges: edges, Nodes: nodes, Sanitizers: test.sanitizers, Gadgets: test.gadgets})
			if actual.Sanitized != test.wantSanitized || !reflect.DeepEqual(actual.Gadgets, test.wantGadgets) {
				t.Fatalf("annotation=%#v", actual)
			}
		})
	}
}
