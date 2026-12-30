package queryprojection

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery/flowresult"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestCompactNodeRetainsDetachedAvailability keeps deployment conditions in public call queries.
func TestCompactNodeRetainsDetachedAvailability(t *testing.T) {
	const signatures = `[{"arity":{"min":1,"max":1},"return_types":["str"]}]`
	node := &basetypes.Node{Meta: map[string]any{basetypes.MetaCallableAvailability: `{"since":"3.9"}`, basetypes.MetaCallableSignatures: signatures, "private": "omitted"}}
	result := NodeInfoFromNode(node)
	want := map[string]any{basetypes.MetaCallableAvailability: `{"since":"3.9"}`, basetypes.MetaCallableSignatures: signatures}
	if !reflect.DeepEqual(result.Meta, want) {
		t.Fatalf("conditions=%v want=%v", result.Meta, want)
	}
	result.Meta[basetypes.MetaCallableAvailability] = "changed"
	if node.Meta[basetypes.MetaCallableAvailability] != want[basetypes.MetaCallableAvailability] {
		t.Fatal("compact conditions alias the graph metadata")
	}
}

// TestNodeProjectionsKeepCompactResultsAndDetachEvidence checks positions, access and arity.
func TestNodeProjectionsKeepCompactResultsAndDetachEvidence(t *testing.T) {
	if got := NodeInfoFromNode(nil); !reflect.DeepEqual(got, toolscontract.NodeInfo{}) {
		t.Fatal(got)
	}
	if got := EvidenceNodeInfoFromNode(nil); !reflect.DeepEqual(got, toolscontract.NodeInfo{}) {
		t.Fatal(got)
	}
	arity := basetypes.ExactArity(2)
	node := &basetypes.Node{
		TypeName: "Owner", ResolutionState: basetypes.ResolutionExternal,
		ID: "node", Name: "callable", Kind: basetypes.KindFunction, FilePath: "file.go", StartLine: 2, EndLine: 4, StartCol: 3, EndCol: 8,
		ArgCount: &arity, AccessScopeState: basetypes.AccessScopeStateComplete,
		AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeModule, Grants: []basetypes.AccessGrant{{Identity: "friend"}}}},
		Meta:         map[string]any{basetypes.MetaPosition: int64(2), basetypes.MetaParameterKind: "parameter", basetypes.MetaReferenceMode: "reference", basetypes.MetaParameterSourceName: "input", basetypes.MetaReceiverBinding: "receiver", basetypes.MetaVariadic: true},
	}
	want := toolscontract.NodeInfo{ID: "node", Name: "callable", Kind: basetypes.KindFunction, FilePath: "file.go", StartLine: 2, EndLine: 4, StartCol: 3, EndCol: 8, ParameterPosition: 2, ParameterKind: "parameter", ReferenceMode: "reference", ParameterSourceName: "input", ReceiverBinding: "receiver", Variadic: true, TypeName: "Owner", ResolutionState: basetypes.ResolutionExternal}
	if got := NodeInfoFromNode(node); !reflect.DeepEqual(got, want) {
		t.Fatalf("compact=%+v want=%+v", got, want)
	}
	full := EvidenceNodeInfoFromNode(node)
	want.Meta, want.ArgCount = node.Meta, node.ArgCount
	want.AccessScopeState, want.AccessScopes = node.AccessScopeState, node.AccessScopes
	if !reflect.DeepEqual(full, want) {
		t.Fatalf("evidence=%+v want=%+v", full, want)
	}
	full.Meta[basetypes.MetaParameterKind] = "mutated"
	*full.ArgCount.Max = 8
	full.AccessScopes[0].Grants[0].Identity = "mutated"
	if node.Meta[basetypes.MetaParameterKind] != "parameter" || *node.ArgCount.Max != 2 || node.AccessScopes[0].Grants[0].Identity != "friend" {
		t.Fatal("evidence retains mutable base data")
	}
}

// TestEdgeProjectionPreservesCanonicalFacts checks the entire shared edge projection.
func TestEdgeProjectionPreservesCanonicalFacts(t *testing.T) {
	if got := EdgeInfoFromEdge(nil); !reflect.DeepEqual(got, toolscontract.EdgeInfo{}) {
		t.Fatal(got)
	}
	edge := &basetypes.Edge{
		From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "file.go", Line: 3, SourceCol: 7,
		Origin: basetypes.OriginASTResolved, Alias: "alias", CrossRepo: true,
		TargetModuleClass: basetypes.ModuleClass(1), ResolutionState: basetypes.ResolutionState(1), TargetRelation: basetypes.TargetRelation(1),
		ResolutionEvidence: basetypes.ResolutionEvidence(1), CallBoundaryKind: basetypes.CallBoundaryKind(1),
		Vias: []string{"via"}, Meta: map[string]any{basetypes.MetaCandidateCount: int64(2), basetypes.MetaCallReceiverMode: "bound", basetypes.MetaCandidate: true, basetypes.MetaCandidateStatus: "candidate", basetypes.MetaFactOrigin: "enriched", basetypes.MetaAnalysisRevision: "revision"},
	}
	want := toolscontract.EdgeInfo{
		From: "caller", To: "callee", Kind: basetypes.EdgeCalls, SourceFile: "file.go", Line: 3, SourceCol: 7,
		Origin: basetypes.OriginASTResolved, Alias: "alias", CrossRepo: true,
		TargetModuleClass: edge.TargetModuleClass, TargetResolutionState: edge.ResolutionState, TargetRelation: edge.TargetRelation,
		ResolutionEvidence: edge.ResolutionEvidence, CallBoundaryKind: edge.CallBoundaryKind,
		Vias: []string{"via"}, Meta: edge.Meta, CandidateCount: 2, CallReceiverMode: "bound", Candidate: true, CandidateStatus: "candidate", FactOrigin: "enriched", AnalysisRevision: "revision",
		Confidence: flowresult.EffectiveEdgeConfidence(edge), ConfidenceSource: toolscontract.ConfidenceSourceOriginPolicy, ResolutionState: string(querypolicy.StateResolved),
		CandidateNodeIDs: []string{},
	}
	got := EdgeInfoFromEdge(edge)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("projection=%+v want=%+v", got, want)
	}
	got.Meta[basetypes.MetaCandidateCount] = 9
	got.Vias[0] = "mutated"
	if edge.Meta[basetypes.MetaCandidateCount] != int64(2) || edge.Vias[0] != "via" {
		t.Fatal("edge evidence retains mutable base data")
	}
	span, ok := basetypes.CallSourceSpanMetadata(basetypes.SyntaxFact{
		Type: "call_expression", StartByte: 10, EndByte: 20, StartLine: 3, StartCol: 7, EndLine: 3, EndCol: 17,
	})
	if !ok {
		t.Fatal("invalid source span fixture")
	}
	edge.Meta[basetypes.MetaCallSourceSpan] = span
	projected := EdgeInfoFromEdge(edge)
	if got, valid := basetypes.CallSourceSpanFromMeta(projected.Meta); !valid || got.EndByte != 20 {
		t.Fatalf("projected edge lost its exact source span: %#v", projected.Meta)
	}
	projected.Meta[basetypes.MetaCallSourceSpan].(map[string]any)["EndByte"] = uint32(30)
	if span["EndByte"] != uint32(20) {
		t.Fatal("projected call span aliases parser metadata")
	}
}

// TestProjectionNumericMetadata handles persisted JSON numbers and absent values.
func TestProjectionNumericMetadata(t *testing.T) {
	for _, test := range []struct {
		name  string
		value any
		want  int
	}{
		{"int", 3, 3}, {"int64", int64(4), 4}, {"float", float64(5), 5}, {"invalid", "bad", 0}, {"nil", nil, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{Meta: map[string]any{basetypes.MetaPosition: test.value}}
			edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaCandidateCount: test.value}}
			if got := NodeInfoFromNode(node).ParameterPosition; got != test.want {
				t.Fatalf("node metadata=%d want=%d", got, test.want)
			}
			if got := EdgeInfoFromEdge(edge).CandidateCount; got != test.want {
				t.Fatalf("edge metadata=%d want=%d", got, test.want)
			}
		})
	}
}
