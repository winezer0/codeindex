package typecandidate

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
)

func TestCandidateSelectionAndReturnSlots(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	source := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{
			Role: basetypes.TypeCandidateValue, Raw: "User | Admin", Annotation: basetypes.TypeAnnotationComposite,
			Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType,
		}},
	}}
	callable := &basetypes.Node{ID: "function", Kind: basetypes.KindFunction}
	declared := &basetypes.Node{ID: "declared", Kind: basetypes.KindType}
	inferred := &basetypes.Node{ID: "inferred", Kind: basetypes.KindType}
	for _, node := range []*basetypes.Node{source, callable, declared, inferred} {
		graph.AddNodeContext(ctx, node)
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: source.ID, To: declared.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: "ast_annotation"}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: source.ID, To: inferred.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceDataflow}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: callable.ID, To: inferred.ID, Kind: basetypes.EdgeReturns, Meta: map[string]any{basetypes.MetaReturnPosition: 1, basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: callable.ID, To: declared.ID, Kind: basetypes.EdgeReturns, Meta: map[string]any{basetypes.MetaReturnPosition: 0, basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: callable.ID, To: inferred.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReturn), basetypes.MetaReturnPosition: 2, basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceLSP}})

	candidates, err := ListTypeCandidates(ctx, graph, source.ID)
	if err != nil || len(candidates) != 2 {
		t.Fatalf("ListTypeCandidates() = %#v, %v", candidates, err)
	}
	selected := basetypes.SelectEffectiveTypes(candidates)
	if len(selected) != 1 || selected[0].Target.ID != declared.ID {
		t.Fatalf("SelectEffectiveTypes() = %#v", selected)
	}
	returns, err := ListReturnTypeCandidates(ctx, graph, callable.ID)
	if err != nil || len(returns) != 3 || returns[0].ReturnPosition != 0 || returns[1].ReturnPosition != 1 || returns[2].ReturnPosition != 2 {
		t.Fatalf("ListReturnTypeCandidates() = %#v, %v", returns, err)
	}
}

func TestListTypeSlotsDecodesTargetFreeDeclarations(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	node := &basetypes.Node{ID: "function", Kind: basetypes.KindFunction, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{
			Role: basetypes.TypeCandidateReturn, ReturnPosition: 1, Raw: "A | B",
			Annotation: basetypes.TypeAnnotationComposite, Shape: basetypes.DeclaredTypeShapeUnion,
			Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType,
		}},
	}}
	graph.AddNodeContext(ctx, node)
	slots, err := ListTypeSlots(ctx, graph, node.ID)
	if err != nil || len(slots) != 1 || slots[0].ReturnPosition != 1 || slots[0].Raw != "A | B" {
		t.Fatalf("ListTypeSlots() = %#v, %v", slots, err)
	}
}

func TestSQLiteCandidateMetadataRoundTrip(t *testing.T) {
	graph, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "candidates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = graph.Close() })
	ctx := context.Background()
	source := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{
			Role: basetypes.TypeCandidateValue, Raw: "User | Admin", Annotation: basetypes.TypeAnnotationComposite,
			Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType,
		}},
		basetypes.MetaTypeCandidateCapacity: []basetypes.TypeCandidateCapacityFact{{Provider: "lsp", Role: basetypes.TypeCandidateReceiver, OriginalCount: 10, RetainedCount: 8, Overflowed: true}},
	}}
	target := &basetypes.Node{ID: "user", Kind: basetypes.KindType, Name: "User"}
	if err := graph.AddNodeContext(ctx, source); err != nil {
		t.Fatal(err)
	}
	if err := graph.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: source.ID, To: target.ID, Kind: basetypes.EdgeTypeCandidate, Origin: basetypes.OriginLSPResolved, Meta: map[string]any{
		basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReceiver), basetypes.MetaDeclaredType: "User",
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: "lsp",
	}}
	if err := graph.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}

	candidates, err := ListReceiverTypeCandidates(ctx, graph, source.ID)
	if err != nil || len(candidates) != 1 {
		t.Fatalf("ListReceiverTypeCandidates() = %#v, %v", candidates, err)
	}
	if candidates[0].Raw != "User" || candidates[0].Evidence.Source != "lsp" || candidates[0].Role != basetypes.TypeCandidateReceiver {
		t.Fatalf("round-trip candidate = %#v", candidates[0])
	}
	slots, err := ListTypeSlots(ctx, graph, source.ID)
	if err != nil || len(slots) != 1 || slots[0].Raw != "User | Admin" {
		t.Fatalf("round-trip slots = %#v, %v", slots, err)
	}
	capacity, err := ListTypeCandidateCapacity(ctx, graph, source.ID)
	if err != nil || len(capacity) != 1 || !capacity[0].Overflowed || capacity[0].OriginalCount != 10 || capacity[0].RetainedCount != 8 {
		t.Fatalf("round-trip capacity = %#v, %v", capacity, err)
	}
}

func TestSQLitePreservesRepeatedTargetAcrossTypeSlots(t *testing.T) {
	graph, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "slot_identity.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = graph.Close() })
	ctx := context.Background()
	callable := &basetypes.Node{ID: "callable", Kind: basetypes.KindFunction}
	target := &basetypes.Node{ID: "type", Kind: basetypes.KindType}
	if err := graph.AddNodeContext(ctx, callable); err != nil {
		t.Fatal(err)
	}
	if err := graph.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	for position := 0; position < 2; position++ {
		if err := graph.AddEdgeContext(ctx, &basetypes.Edge{From: callable.ID, To: target.ID, Kind: basetypes.EdgeReturns, Meta: map[string]any{basetypes.MetaReturnPosition: position, basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := graph.AddEdgeContext(ctx, &basetypes.Edge{
		From: callable.ID, To: target.ID, Kind: basetypes.EdgeTypeCandidate, Origin: basetypes.OriginLSPResolved,
		Meta: map[string]any{
			basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReturn), basetypes.MetaReturnPosition: 2,
			basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: "lsp",
			basetypes.MetaSemanticSource: "provider-a", basetypes.MetaSemanticSources: []string{"provider-a", "provider-b"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	returns, err := ListReturnTypeCandidates(ctx, graph, callable.ID)
	if err != nil || len(returns) != 3 || returns[0].ReturnPosition != 0 || returns[1].ReturnPosition != 1 || returns[2].ReturnPosition != 2 || returns[2].Evidence.Source != "lsp" {
		t.Fatalf("return slots = %#v, %v", returns, err)
	}
	edges, err := graph.GetOutEdgesContext(ctx, callable.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundProviders := false
	for _, edge := range edges {
		if edge.Kind != basetypes.EdgeTypeCandidate {
			continue
		}
		providers, ok := edge.Meta[basetypes.MetaSemanticSources].([]any)
		foundProviders = ok && len(providers) == 2 && providers[0] == "provider-a" && providers[1] == "provider-b"
	}
	if !foundProviders {
		t.Fatalf("semantic provider evidence did not survive SQLite round-trip: %#v", edges)
	}
}

func TestResolveEffectiveTypeAddsQueryOnlyFallback(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	param := &basetypes.Node{ID: "param", Kind: basetypes.KindParam, Language: basetypes.LanguageJavaScript}
	graph.AddNodeContext(ctx, param)
	resolution, err := ResolveEffectiveType(ctx, graph, param.ID, basetypes.TypeCandidateParameter, 0)
	if err != nil || len(resolution.Effective) != 1 || !resolution.UsedFallback {
		t.Fatalf("ResolveEffectiveType() = %#v, %v", resolution, err)
	}
	if resolution.Effective[0].Target.Name != basetypes.TypeNameAny || resolution.Effective[0].Evidence.Source != "fallback" {
		t.Fatalf("fallback candidate = %#v", resolution.Effective[0])
	}
	persisted, err := ListTypeCandidates(ctx, graph, param.ID)
	if err != nil || len(persisted) != 0 {
		t.Fatalf("persisted candidates = %#v, %v", persisted, err)
	}
}

func TestResolveEffectiveTypeAddsFallbackForMissingAnnotationSlot(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	param := &basetypes.Node{ID: "missing-slot", Kind: basetypes.KindParam, Language: basetypes.LanguageJavaScript, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{
			Role: basetypes.TypeCandidateParameter, Annotation: basetypes.TypeAnnotationAbsent,
			Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback},
			Reason:   basetypes.TypeDecisionMissingAnnotation,
		}},
	}}
	graph.AddNodeContext(ctx, param)
	resolution, err := ResolveEffectiveType(ctx, graph, param.ID, basetypes.TypeCandidateParameter, 0)
	if err != nil || !resolution.UsedFallback || len(resolution.Effective) != 1 || len(resolution.Slots) != 1 {
		t.Fatalf("ResolveEffectiveType() = %#v, %v", resolution, err)
	}
}

func TestResolveEffectiveTypeDoesNotFallbackForExplicitSlotOrReturn(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	value := &basetypes.Node{ID: "value", Kind: basetypes.KindLocal, Language: basetypes.LanguageTypeScript, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{Role: basetypes.TypeCandidateValue, Raw: "A | B", Annotation: basetypes.TypeAnnotationComposite, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType}},
	}}
	callable := &basetypes.Node{ID: "callable", Kind: basetypes.KindFunction, Language: basetypes.LanguageTypeScript}
	parseFailure := &basetypes.Node{ID: "parse-failure", Kind: basetypes.KindLocal, Language: basetypes.LanguageTypeScript, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{Role: basetypes.TypeCandidateValue, Raw: "Broken<", Annotation: basetypes.TypeAnnotationUnresolved, Shape: basetypes.DeclaredTypeShapeUnknown, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionParseFailure}},
	}}
	graph.AddNodeContext(ctx, value)
	graph.AddNodeContext(ctx, callable)
	graph.AddNodeContext(ctx, parseFailure)
	valueResolution, err := ResolveEffectiveType(ctx, graph, value.ID, basetypes.TypeCandidateValue, 0)
	if err != nil || len(valueResolution.Effective) != 0 || len(valueResolution.Slots) != 1 || valueResolution.UsedFallback {
		t.Fatalf("composite resolution = %#v, %v", valueResolution, err)
	}
	returnResolution, err := ResolveEffectiveType(ctx, graph, callable.ID, basetypes.TypeCandidateReturn, 0)
	if err != nil || len(returnResolution.Effective) != 0 || returnResolution.UsedFallback {
		t.Fatalf("return resolution = %#v, %v", returnResolution, err)
	}
	parseResolution, err := ResolveEffectiveType(ctx, graph, parseFailure.ID, basetypes.TypeCandidateValue, 0)
	if err != nil || len(parseResolution.Effective) != 0 || len(parseResolution.Slots) != 1 || parseResolution.UsedFallback {
		t.Fatalf("parse-failure resolution = %#v, %v", parseResolution, err)
	}
}

func TestResolveEffectiveTypeDoesNotFallbackWhenSlotFactsConflict(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	node := &basetypes.Node{ID: "mixed-slot", Kind: basetypes.KindLocal, Language: basetypes.LanguageTypeScript, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{
			{Role: basetypes.TypeCandidateValue, Annotation: basetypes.TypeAnnotationAbsent, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback}, Reason: basetypes.TypeDecisionMissingAnnotation},
			{Role: basetypes.TypeCandidateValue, Raw: "A | B", Annotation: basetypes.TypeAnnotationComposite, Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType},
		},
	}}
	graph.AddNodeContext(ctx, node)
	resolution, err := ResolveEffectiveType(ctx, graph, node.ID, basetypes.TypeCandidateValue, 0)
	if err != nil || resolution.UsedFallback || len(resolution.Effective) != 0 || len(resolution.Slots) != 2 {
		t.Fatalf("mixed slot resolution = %#v, %v", resolution, err)
	}
}

func TestResolveEffectiveTypeAddsReturnFallbackOnlyWithValueFlowEvidence(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	callable := &basetypes.Node{ID: "callable", Kind: basetypes.KindFunction, Language: basetypes.LanguageJavaScript}
	value := &basetypes.Node{ID: "value", Kind: basetypes.KindLocal, Language: basetypes.LanguageJavaScript}
	graph.AddNodeContext(ctx, callable)
	graph.AddNodeContext(ctx, value)

	withoutFlow, err := ResolveEffectiveType(ctx, graph, callable.ID, basetypes.TypeCandidateReturn, 0)
	if err != nil || withoutFlow.UsedFallback {
		t.Fatalf("return without value flow = %#v, %v", withoutFlow, err)
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: value.ID, To: callable.ID, Kind: basetypes.EdgeValueFlow})
	withFlow, err := ResolveEffectiveType(ctx, graph, callable.ID, basetypes.TypeCandidateReturn, 0)
	if err != nil || !withFlow.UsedFallback || len(withFlow.Effective) != 1 {
		t.Fatalf("return with value flow = %#v, %v", withFlow, err)
	}
	secondReturn, err := ResolveEffectiveType(ctx, graph, callable.ID, basetypes.TypeCandidateReturn, 2)
	if err != nil || secondReturn.UsedFallback || len(secondReturn.Effective) != 0 {
		t.Fatalf("unproven return position fallback = %#v, %v", secondReturn, err)
	}
	secondValue := &basetypes.Node{ID: "second_value", Kind: basetypes.KindLocal, Language: basetypes.LanguageJavaScript}
	graph.AddNodeContext(ctx, secondValue)
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: secondValue.ID, To: callable.ID, Kind: basetypes.EdgeValueFlow, Meta: map[string]any{basetypes.MetaReturnPosition: 2}})
	secondReturn, err = ResolveEffectiveType(ctx, graph, callable.ID, basetypes.TypeCandidateReturn, 2)
	if err != nil || !secondReturn.UsedFallback || len(secondReturn.Effective) != 1 || secondReturn.Effective[0].ReturnPosition != 2 {
		t.Fatalf("return position fallback = %#v, %v", secondReturn, err)
	}
	goCallable := &basetypes.Node{ID: "go_callable", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}
	graph.AddNodeContext(ctx, goCallable)
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: value.ID, To: goCallable.ID, Kind: basetypes.EdgeValueFlow})
	goResolution, err := ResolveEffectiveType(ctx, graph, goCallable.ID, basetypes.TypeCandidateReturn, 0)
	if err != nil || goResolution.UsedFallback {
		t.Fatalf("Go return fallback = %#v, %v", goResolution, err)
	}
}

func TestResolveEffectiveTypeUsesLanguageCapability(t *testing.T) {
	tests := []struct {
		name     string
		language string
		kind     basetypes.NodeKind
		role     basetypes.TypeCandidateRole
		fallback bool
	}{
		{name: "javascript unsupported syntax", language: basetypes.LanguageJavaScript, kind: basetypes.KindParam, role: basetypes.TypeCandidateParameter, fallback: true},
		{name: "typescript optional annotation", language: basetypes.LanguageTypeScript, kind: basetypes.KindParam, role: basetypes.TypeCandidateParameter, fallback: true},
		{name: "kotlin inferred local", language: basetypes.LanguageKotlin, kind: basetypes.KindLocal, role: basetypes.TypeCandidateReceiver, fallback: true},
		{name: "kotlin required parameter", language: basetypes.LanguageKotlin, kind: basetypes.KindParam, role: basetypes.TypeCandidateParameter},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := graph_memory.New()
			node := &basetypes.Node{ID: test.name, Kind: test.kind, Language: test.language}
			graph.AddNodeContext(context.Background(), node)
			resolution, err := ResolveEffectiveType(context.Background(), graph, node.ID, test.role, 0)
			if err != nil {
				t.Fatal(err)
			}
			if resolution.UsedFallback != test.fallback {
				t.Fatalf("UsedFallback = %v, want %v", resolution.UsedFallback, test.fallback)
			}
		})
	}
}

func TestResolveEffectiveTypeKeepsSlotAndStrongestCandidates(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	source := &basetypes.Node{ID: "value", Kind: basetypes.KindLocal, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{Role: basetypes.TypeCandidateReceiver, Raw: "User | Admin", Annotation: basetypes.TypeAnnotationComposite, Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType}},
	}}
	graph.AddNodeContext(ctx, source)
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "declared", Kind: basetypes.KindType})
	graph.AddNodeContext(ctx, &basetypes.Node{ID: "inferred", Kind: basetypes.KindType})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: source.ID, To: "declared", Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: "ast_annotation",
	}})
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: source.ID, To: "inferred", Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{
		basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReceiver), basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: "dataflow",
	}})

	resolution, err := ResolveEffectiveType(ctx, graph, source.ID, basetypes.TypeCandidateReceiver, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolution.Candidates) != 2 || len(resolution.Effective) != 1 || resolution.Effective[0].TargetID() != "declared" {
		t.Fatalf("ResolveEffectiveType() = %#v", resolution)
	}
	if len(resolution.Slots) != 1 || resolution.Slots[0].Raw != "User | Admin" {
		t.Fatalf("resolved slots = %#v", resolution.Slots)
	}
}

func TestSelectUniqueEffectiveTypePreservesCanonicalAmbiguity(t *testing.T) {
	candidates := []Candidate{
		{Target: basetypes.ToNode{ID: "first"}, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceSemantic, Source: "lsp"}},
		{Target: basetypes.ToNode{ID: "second"}, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceSemantic, Source: "lsp"}},
	}
	keys := map[string]string{"first": "User", "second": "Admin"}
	resolution := ResolveCandidateSetWithKey(candidates, nil, func(candidate Candidate) string { return keys[candidate.TargetID()] })
	if _, ok := SelectUniqueEffectiveType(resolution, func(candidate Candidate) string { return keys[candidate.TargetID()] }); ok {
		t.Fatal("different canonical types must remain ambiguous")
	}
	keys["second"] = "User"
	equivalentResolution := ResolveCandidateSetWithKey(candidates, nil, func(candidate Candidate) string { return keys[candidate.TargetID()] })
	if candidate, ok := SelectUniqueEffectiveType(equivalentResolution, func(candidate Candidate) string { return keys[candidate.TargetID()] }); !ok || candidate.TargetID() != "first" {
		t.Fatalf("equivalent candidates = %#v, %v", candidate, ok)
	}
}

func TestResolveCandidateSetDerivesConflictsFromAllNonFallbackEvidence(t *testing.T) {
	resolution := ResolveCandidateSetWithKey([]Candidate{
		{Target: basetypes.ToNode{ID: "declared"}, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}},
		{Target: basetypes.ToNode{ID: "inferred"}, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceInferred, Source: basetypes.TypeEvidenceSourceDataflow}},
		{Target: basetypes.ToNode{Name: basetypes.TypeNameAny}, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback}},
	}, nil, func(candidate Candidate) string {
		if candidate.Evidence.Source == basetypes.TypeEvidenceSourceFallback {
			return "Any"
		}
		return candidate.TargetID()
	})
	if len(resolution.Effective) != 1 || resolution.Effective[0].TargetID() != "declared" {
		t.Fatalf("effective candidates = %#v", resolution.Effective)
	}
	if len(resolution.Conflicts) != 1 || len(resolution.Conflicts[0].Candidates) != 2 {
		t.Fatalf("conflicts = %#v", resolution.Conflicts)
	}
	wantKeys := []string{"declared", "inferred"}
	if !reflect.DeepEqual(resolution.Conflicts[0].CanonicalKeys, wantKeys) {
		t.Fatalf("conflict keys = %#v, want %#v", resolution.Conflicts[0].CanonicalKeys, wantKeys)
	}
	if _, ok := SelectUniqueEffectiveType(resolution, func(candidate Candidate) string { return candidate.TargetID() }); ok {
		t.Fatal("known conflicts must prevent unique effective type selection")
	}
}

func TestListTypeCandidateCapacityFiltersResolutionSlot(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	node := &basetypes.Node{ID: "capacity", Kind: basetypes.KindFunction, Language: basetypes.LanguagePython, Meta: map[string]any{
		basetypes.MetaTypeCandidateCapacity: []basetypes.TypeCandidateCapacityFact{
			{Provider: "python", Role: basetypes.TypeCandidateReturn, OriginalCount: 10, RetainedCount: 8, Overflowed: true},
			{Provider: "python", Role: basetypes.TypeCandidateReturn, ReturnPosition: 1, OriginalCount: 2, RetainedCount: 2},
		},
	}}
	graph.AddNodeContext(ctx, node)
	resolution, err := ResolveEffectiveType(ctx, graph, node.ID, basetypes.TypeCandidateReturn, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolution.Capacity) != 1 || resolution.Capacity[0].ReturnPosition != 1 || resolution.Capacity[0].OriginalCount != 2 {
		t.Fatalf("capacity = %#v", resolution.Capacity)
	}
}

// TestCandidateListsIgnoreUnrelatedNeighbors guards sparse, mixed-role adjacency.
func TestCandidateListsIgnoreUnrelatedNeighbors(t *testing.T) {
	ctx := t.Context()
	g := graph_memory.New()
	source := &basetypes.Node{ID: "source", Kind: basetypes.KindFunction}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindType, Name: "Target"}
	empty := &basetypes.Node{ID: "empty", Kind: basetypes.KindFunction}
	var edges []*basetypes.Edge
	for i := 1; i <= 256; i++ {
		for _, id := range []string{source.ID, empty.ID} {
			edges = append(edges, &basetypes.Edge{From: id, To: target.ID, Kind: basetypes.EdgeReferences, Line: i})
		}
	}
	for _, fact := range []struct {
		kind basetypes.EdgeKind
		meta map[string]any
	}{
		{basetypes.EdgeReturns, map[string]any{basetypes.MetaReturnPosition: 2}},
		{basetypes.EdgeTypedAs, map[string]any{}},
		{basetypes.EdgeTypeCandidate, map[string]any{
			basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReturn),
			basetypes.MetaReturnPosition:    1,
		}},
		{basetypes.EdgeTypeCandidate, map[string]any{
			basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateValue),
		}},
	} {
		fact.meta[basetypes.MetaTypeEvidenceSource] = basetypes.TypeEvidenceSourceASTAnnotation
		edges = append(edges, &basetypes.Edge{From: source.ID, To: target.ID, Kind: fact.kind, Meta: fact.meta})
	}
	if err := g.AddBatchContext(ctx, []*basetypes.Node{source, target, empty}, edges); err != nil {
		t.Fatal(err)
	}
	returns, err := ListReturnTypeCandidates(ctx, g, source.ID)
	if err != nil || len(returns) != 2 || returns[0].ReturnPosition != 1 || returns[1].ReturnPosition != 2 {
		t.Fatalf("return candidates = %+v, err = %v", returns, err)
	}
	values, err := ListTypeCandidates(ctx, g, source.ID)
	if err != nil || len(values) != 2 {
		t.Fatalf("value candidates = %+v, err = %v", values, err)
	}
	for _, value := range values {
		if value.Role != basetypes.TypeCandidateValue || value.Target.ID != target.ID {
			t.Fatalf("unexpected value candidate: %+v", value)
		}
	}
	got, err := ListReturnTypeCandidates(ctx, g, empty.ID)
	if err != nil || got != nil {
		t.Fatalf("unrelated neighbors yielded %+v, err = %v", got, err)
	}
}
