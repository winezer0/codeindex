package calltarget

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/resolver/candidatepipeline"
	"github.com/winezer0/parser/basetypes"
)

// TestInterfaceReceiverCandidateHandlesUniqueAndAmbiguousMethods verifies receiver adaptation.
func TestInterfaceReceiverCandidateHandlesUniqueAndAmbiguousMethods(t *testing.T) {
	method := &basetypes.Node{ID: "service.run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Service", PkgName: "api"}
	edge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReceiverType: "api.Service"}}
	ctx := &ResolverContext{nodesByName: map[string][]*basetypes.Node{"run": {method}}}
	if got := interfaceReceiverCandidate(ctx, edge, "run"); got != method {
		t.Fatalf("interfaceReceiverCandidate() = %#v", got)
	}
	ctx.nodesByName["run"] = append(ctx.nodesByName["run"], &basetypes.Node{ID: "other.run", Kind: basetypes.KindMethod, TypeName: "Service", PkgName: "api"})
	if got := interfaceReceiverCandidate(ctx, edge, "run"); got != nil {
		t.Fatalf("ambiguous interfaceReceiverCandidate() = %#v", got)
	}
	if interfaceReceiverCandidate(nil, edge, "run") != nil || interfaceReceiverCandidate(ctx, edge, "") != nil {
		t.Fatal("invalid receiver inputs must not resolve")
	}
}

// TestInferConcreteInterfaceReceiverTypeRequiresOneStableLocalInitializer checks dynamic receiver narrowing.
func TestInferConcreteInterfaceReceiverTypeRequiresOneStableLocalInitializer(t *testing.T) {
	tests := []struct {
		name          string
		receiverVary  bool
		receiverProof string
		implementors  []*basetypes.Node
		want          string
	}{
		{
			name: "unique concrete initializer", receiverProof: basetypes.ReceiverEvidenceTyped,
			implementors: []*basetypes.Node{{ID: "impl", Kind: basetypes.KindType, Name: "InterfaceImpl", PkgName: "cmd_exec"}},
			want:         "cmd_exec.InterfaceImpl",
		},
		{
			name: "ambiguous initializers", receiverProof: basetypes.ReceiverEvidenceTyped,
			implementors: []*basetypes.Node{
				{ID: "impl-a", Kind: basetypes.KindType, Name: "InterfaceImpl", PkgName: "cmd_exec"},
				{ID: "impl-b", Kind: basetypes.KindType, Name: "OtherImpl", PkgName: "cmd_exec"},
			},
		},
		{
			name: "mutable receiver", receiverVary: true, receiverProof: basetypes.ReceiverEvidenceTyped,
			implementors: []*basetypes.Node{{ID: "impl", Kind: basetypes.KindType, Name: "InterfaceImpl", PkgName: "cmd_exec"}},
		},
		{
			name: "explicit receiver annotation", receiverProof: basetypes.ReceiverEvidenceExplicit,
			implementors: []*basetypes.Node{{ID: "impl", Kind: basetypes.KindType, Name: "InterfaceImpl", PkgName: "cmd_exec"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, FilePath: "main.go", ScopeID: "scope"}
			local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "runner", FilePath: "main.go", StartLine: 4, ScopeID: "scope"}
			call := &basetypes.Edge{From: caller.ID, SourceFile: "main.go", Line: 10, Meta: map[string]any{
				basetypes.MetaReceiver: "runner", basetypes.MetaReceiverType: "iface.VulnRunner",
				basetypes.MetaReceiverEvidence: test.receiverProof, basetypes.MetaCallReceiverValues: []string{local.ID},
			}}
			if test.receiverVary {
				call.Meta[basetypes.MetaReceiverMayVary] = true
			}
			nodesByID := map[string]*basetypes.Node{caller.ID: caller, local.ID: local}
			instantiations := make([]*basetypes.Edge, 0, len(test.implementors))
			for _, implementor := range test.implementors {
				nodesByID[implementor.ID] = implementor
				instantiations = append(instantiations, &basetypes.Edge{
					From: caller.ID, To: implementor.ID, Kind: basetypes.EdgeInstantiates,
					SourceFile: "main.go", Line: local.StartLine,
				})
			}
			ctx := &ResolverContext{
				nodeByID: nodesByID, outEdgesByNode: map[string][]*basetypes.Edge{caller.ID: instantiations},
			}
			got := inferConcreteInterfaceReceiverType(ctx, call)
			if got != test.want {
				t.Fatalf("inferConcreteInterfaceReceiverType() = %q, want %q", got, test.want)
			}
		})
	}
}

// TestValueAndTypeAdaptersUseResolverIndexes verifies local value and typed-as reads.
func TestValueAndTypeAdaptersUseResolverIndexes(t *testing.T) {
	localEarly := &basetypes.Node{ID: "early", Kind: basetypes.KindLocal, Name: "value", FilePath: "main.go", StartLine: 2}
	localLate := &basetypes.Node{ID: "late", Kind: basetypes.KindLocal, Name: "value", FilePath: "main.go", StartLine: 5}
	typeNode := &basetypes.Node{ID: "service", Kind: basetypes.KindType, Name: "Service"}
	typedAs := &basetypes.Edge{From: localLate.ID, To: typeNode.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation,
	}}
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{localEarly, localLate, typeNode}, []*basetypes.Edge{typedAs})
	ctx := &ResolverContext{
		context:        context.Background(),
		nodesByName:    map[string][]*basetypes.Node{"value": {localEarly, localLate}},
		nodeByID:       map[string]*basetypes.Node{typeNode.ID: typeNode},
		outEdgesByNode: map[string][]*basetypes.Edge{localLate.ID: {nil, typedAs}},
	}
	call := &basetypes.Edge{SourceFile: "main.go", Line: 8}
	if got := sameFileValueCandidate(ctx, call, "value"); got != localLate {
		t.Fatalf("sameFileValueCandidate() = %#v", got)
	}
	if got, truncated := New(graph).localReceiverFlowType(ctx, localLate.ID); got != "Service" || truncated {
		t.Fatalf("localReceiverFlowType() = %q, truncated=%v", got, truncated)
	}
}

func TestLocalTypedAsTypeRejectsTiedAmbiguity(t *testing.T) {
	first := &basetypes.Node{ID: "first", Kind: basetypes.KindType, Name: "First"}
	second := &basetypes.Node{ID: "second", Kind: basetypes.KindType, Name: "Second"}
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal}
	firstEdge := &basetypes.Edge{From: local.ID, To: first.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReceiver), basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceLSP}}
	secondEdge := &basetypes.Edge{From: local.ID, To: second.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateReceiver), basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceSemantic), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceLSP}}
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{local, first, second}, []*basetypes.Edge{firstEdge, secondEdge})
	ctx := &ResolverContext{
		context:        context.Background(),
		nodeByID:       map[string]*basetypes.Node{first.ID: first, second.ID: second},
		outEdgesByNode: map[string][]*basetypes.Edge{local.ID: {firstEdge, secondEdge}},
	}
	if got, truncated := New(graph).localReceiverFlowType(ctx, local.ID); got != "" || truncated {
		t.Fatalf("ambiguous local type = %q, truncated=%v, want empty", got, truncated)
	}
}

func TestLocalTypedAsTypeUsesBoundedValueFlow(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	typeNode := &basetypes.Node{ID: "service", Kind: basetypes.KindType, Name: "Service"}
	values := []*basetypes.Node{{ID: "receiver", Kind: basetypes.KindLocal}, {ID: "assigned", Kind: basetypes.KindLocal}, {ID: "origin", Kind: basetypes.KindLocal}}
	edges := []*basetypes.Edge{
		{From: values[1].ID, To: values[0].ID, Kind: basetypes.EdgeValueFlow},
		{From: values[2].ID, To: values[1].ID, Kind: basetypes.EdgeArgOf},
		{From: values[2].ID, To: typeNode.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
	}
	graph.AddBatchContext(ctx, append(values, typeNode), edges)
	resolver := New(graph)
	resolverContext := &ResolverContext{context: ctx, nodeByID: map[string]*basetypes.Node{typeNode.ID: typeNode}}
	if got, truncated := resolver.localReceiverFlowType(resolverContext, values[0].ID); got != "Service" || truncated {
		t.Fatalf("receiver flow type = %q, truncated=%v", got, truncated)
	}
}

func TestLocalReceiverFlowUsesResolverSnapshotReader(t *testing.T) {
	ctx := context.Background()
	snapshot := graph_memory.New()
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal}
	typeNode := &basetypes.Node{ID: "service", Kind: basetypes.KindType, Name: "Service"}
	typedAs := &basetypes.Edge{From: local.ID, To: typeNode.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{
		basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation,
	}}
	snapshot.AddBatchContext(ctx, []*basetypes.Node{local, typeNode}, []*basetypes.Edge{typedAs})
	resolver := New(graph_memory.New())
	got, truncated := resolver.localReceiverFlowType(&ResolverContext{context: ctx, reader: snapshot}, local.ID)
	if got != "Service" || truncated {
		t.Fatalf("snapshot receiver type = %q, truncated=%v", got, truncated)
	}
}

func TestLocalTypedAsTypeRejectsTruncatedValueFlow(t *testing.T) {
	graph := graph_memory.New()
	ctx := context.Background()
	for index := 0; index <= typecandidate.ReceiverFlowMaxDepth+1; index++ {
		graph.AddNodeContext(ctx, &basetypes.Node{ID: fmt.Sprintf("value-%d", index), Kind: basetypes.KindLocal})
		if index > 0 {
			graph.AddEdgeContext(ctx, &basetypes.Edge{From: fmt.Sprintf("value-%d", index), To: fmt.Sprintf("value-%d", index-1), Kind: basetypes.EdgeValueFlow})
		}
	}
	resolver := New(graph)
	resolverContext := &ResolverContext{context: ctx}
	if got, truncated := resolver.localReceiverFlowType(resolverContext, "value-0"); got != "" || !truncated {
		t.Fatalf("truncated receiver flow = %q, truncated=%v", got, truncated)
	}
	call := &basetypes.Edge{From: "caller", To: "unresolved", Kind: basetypes.EdgeCalls}
	facts := &receiverVariableFacts{resolver: resolver, ctx: resolverContext, edge: call, local: &basetypes.Node{ID: "value-0", Kind: basetypes.KindLocal}, localRead: true}
	if got := facts.ValueFlow(); got != "" || call.Meta[basetypes.MetaTypeDecisionReason] != string(basetypes.TypeDecisionValueFlowLimit) {
		t.Fatalf("truncated receiver facts = %q, metadata=%v", got, call.Meta)
	}
}

// TestReceiverNodeScopeMatchesUsesCanonicalCallerScope verifies scoped and package fallbacks.
func TestReceiverNodeScopeMatchesUsesCanonicalCallerScope(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", ScopeID: "scope", PkgName: "client"}
	edge := &basetypes.Edge{From: caller.ID}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	if !receiverNodeScopeMatches(ctx, edge, &basetypes.Node{ScopeID: "scope"}) || receiverNodeScopeMatches(ctx, edge, &basetypes.Node{ScopeID: "other"}) {
		t.Fatal("scope matching returned an invalid result")
	}
	caller.ScopeID = ""
	if !receiverNodeScopeMatches(ctx, edge, &basetypes.Node{PkgName: "client"}) || receiverNodeScopeMatches(ctx, edge, &basetypes.Node{PkgName: "service"}) {
		t.Fatal("package matching returned an invalid result")
	}
	if receiverNodeScopeMatches(nil, edge, caller) {
		t.Fatal("nil context must not match")
	}
}

// TestFilterCandidatesByEdgeTargetKindRequiresImportEvidence verifies structural filtering boundaries.
func TestFilterCandidatesByEdgeTargetKindRequiresImportEvidence(t *testing.T) {
	function := &basetypes.Node{ID: "function", Kind: basetypes.KindFunction}
	method := &basetypes.Node{ID: "method", Kind: basetypes.KindMethod}
	candidates := []*basetypes.Node{function, method}
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "run", PkgName: "api", IsResolved: false}
	edge := &basetypes.Edge{Kind: basetypes.EdgeCalls, To: target.InitToNodeID(), Meta: map[string]any{basetypes.MetaImportPath: "api"}}
	if got := filterCandidatesByEdgeTargetKind(edge, candidates); len(got) != 1 || got[0] != method {
		t.Fatalf("filterCandidatesByEdgeTargetKind() = %#v", got)
	}
	if got := filterCandidatesByEdgeTargetKind(nil, candidates); len(got) != 2 {
		t.Fatalf("nil-edge candidates = %#v", got)
	}
}

// TestCompositionTargetFailureReasonDetectsAmbiguousTypes verifies failure classification.
func TestCompositionTargetFailureReasonDetectsAmbiguousTypes(t *testing.T) {
	edge := &basetypes.Edge{To: basetypes.ToNode{NodeKind: basetypes.KindType, TypeName: "Service", IsResolved: false}.InitToNodeID()}
	typeA := &basetypes.Node{ID: "a", Kind: basetypes.KindType}
	typeB := &basetypes.Node{ID: "b", Kind: basetypes.KindType}
	ctx := &ResolverContext{nodesByName: map[string][]*basetypes.Node{"Service": {typeA, typeB}}}
	if got := compositionTargetFailureReason(ctx, edge); got != basetypes.ResolverReasonCompositionTargetAmbiguous {
		t.Fatalf("compositionTargetFailureReason() = %q", got)
	}
	if got := compositionTargetFailureReason(nil, edge); got != basetypes.ResolverReasonCompositionTargetUnresolved {
		t.Fatalf("nil-context reason = %q", got)
	}
}

// TestReplaceConstructorCallWithInstantiation verifies constructor graph mutation.
func TestReplaceConstructorCallWithInstantiation(t *testing.T) {
	graph := graph_memory.New()
	typeNode := &basetypes.Node{ID: "service", Kind: basetypes.KindType, Name: "Service"}
	call := &basetypes.Edge{From: "caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Service", IsResolved: false}.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, ResolutionState: basetypes.ResolutionUnresolved}
	if err := graph.AddNodeContext(context.Background(), typeNode); err != nil {
		t.Fatal(err)
	}
	if err := graph.AddEdgeContext(context.Background(), call); err != nil {
		t.Fatal(err)
	}
	ctx := &ResolverContext{context: context.Background(), nodeByID: map[string]*basetypes.Node{typeNode.ID: typeNode}, nodesByName: map[string][]*basetypes.Node{"Service": {typeNode}}}
	resolver := New(graph)
	if !resolver.replaceConstructorCallWithInstantiation(ctx, call, "Service") {
		t.Fatal("constructor call was not replaced")
	}
	if err := resolver.publishResolverMutations(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	ctx.pendingReindexes = nil
	if !resolver.hasResolvedInstantiationTarget(ctx, call, "Service") {
		t.Fatal("resolved instantiation was not found")
	}
	duplicate := &basetypes.Edge{From: "caller", To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Service", IsResolved: false}.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7, Meta: map[string]any{basetypes.MetaIsConstructor: true}}
	if err := graph.AddEdgeContext(context.Background(), duplicate); err != nil {
		t.Fatal(err)
	}
	if !resolver.removeDuplicateConstructorCall(ctx, duplicate) {
		t.Fatal("duplicate constructor call was not removed")
	}
	if err := resolver.publishResolverMutations(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestReturnsToCalleePrefersExactSourceColumn(t *testing.T) {
	legacyTarget := &basetypes.Node{ID: "legacy", Name: "Wrong", Kind: basetypes.KindFunction}
	exactTarget := &basetypes.Node{ID: "exact", Name: "Right", Kind: basetypes.KindFunction}
	binding := &basetypes.Edge{Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 9, SourceCol: 24}
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{"legacy": legacyTarget, "exact": exactTarget},
		callsBySite: buildCallsiteIndex([]*basetypes.Edge{
			{To: "legacy", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 9},
			{To: "exact", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 9, SourceCol: 24},
		}),
	}
	if got := New(graph_memory.New()).returnsToCallee(ctx, binding); got != exactTarget {
		t.Fatalf("returnsToCallee() = %#v, want exact-column target %#v", got, exactTarget)
	}
}

func TestHasResolvedInstantiationTargetRequiresMatchingArity(t *testing.T) {
	typeNode := &basetypes.Node{ID: "service", Kind: basetypes.KindType, Name: "Service"}
	graph := graph_memory.New()
	if err := graph.AddNodeContext(context.Background(), typeNode); err != nil {
		t.Fatal(err)
	}
	instantiation := &basetypes.Edge{
		From: "caller", To: typeNode.ID, Kind: basetypes.EdgeInstantiates,
		SourceFile: "main.go", Line: 7, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(1)),
	}
	if err := graph.AddEdgeContext(context.Background(), instantiation); err != nil {
		t.Fatal(err)
	}
	ctx := &ResolverContext{
		context: context.Background(), nodeByID: map[string]*basetypes.Node{typeNode.ID: typeNode},
	}
	resolver := New(graph)
	call := &basetypes.Edge{
		From: "caller", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 7,
		ArgCount: basetypes.ArityPtr(basetypes.ExactArity(2)),
	}
	if resolver.hasResolvedInstantiationTarget(ctx, call, "Service") {
		t.Fatal("a one-argument instantiation must not suppress a distinct two-argument call")
	}
	call.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(1))
	if !resolver.hasResolvedInstantiationTarget(ctx, call, "Service") {
		t.Fatal("matching arity should identify the existing instantiation")
	}
}

// TestResolveUnmatchedReceiverCallPreservesCandidateEvidence verifies non-authoritative receiver handling.
func TestResolveUnmatchedReceiverCallPreservesCandidateEvidence(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo, UnitID: "unit"}
	method := &basetypes.Node{ID: "service.run", Kind: basetypes.KindMethod, Name: "run", TypeName: "Service", Language: basetypes.LanguageGo, UnitID: "unit", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPublic}}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls, To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "run", TypeName: "Service", IsResolved: false}.InitToNodeID(), Meta: map[string]any{basetypes.MetaReceiverType: "Service", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped}}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, nodesByName: map[string][]*basetypes.Node{"run": {method}}, callCandidateCache: make(map[string]candidatepipeline.Evaluation)}
	changed, err := New(graph_memory.New()).resolveUnmatchedReceiverCall(ctx, edge, basetypes.ToNodeFromID(edge.To), "run")
	if err != nil || !changed {
		t.Fatalf("resolveUnmatchedReceiverCall() = (%t, %v)", changed, err)
	}
	ids := candidateIDsFromEdge(edge)
	if len(ids) != 1 || ids[0] != method.ID {
		t.Fatalf("candidate IDs = %#v", ids)
	}
}

// TestFilterImpossibleStaticReceivers retains uncertain and dynamically dispatched methods.
func TestFilterImpossibleStaticReceivers(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", ScopeID: "scope", Language: basetypes.LanguageJava}
	edge := &basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeCalls}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}}
	for _, test := range []struct {
		name, owner string
		static      bool
		visibility  string
		want        bool
	}{
		{"private static conflict", "Wrapper", true, basetypes.VisibilityPrivate, false},
		{"public static unknown inheritance", "Wrapper", true, basetypes.VisibilityPublic, true},
		{"private dynamic", "Wrapper", false, basetypes.VisibilityPrivate, true},
		{"unknown owner", "", true, basetypes.VisibilityPrivate, true},
		{"matching receiver", "Client", true, basetypes.VisibilityPrivate, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			candidate := &basetypes.Node{ID: "method", Kind: basetypes.KindMethod, TypeName: test.owner, ScopeID: "scope", Language: basetypes.LanguageJava, Meta: map[string]any{basetypes.MetaIsStatic: test.static, basetypes.MetaVisibility: test.visibility}}
			got := filterImpossibleStaticReceivers(ctx, edge, "Client", []*basetypes.Node{candidate})
			if (len(got) > 0) != test.want {
				t.Fatalf("retained = %v, want %t", got, test.want)
			}
		})
	}
}

// TestResolveTypeRelationAppliesScopedDecision verifies read-only selection and graph-state application.
func TestResolveTypeRelationAppliesScopedDecision(t *testing.T) {
	child := &basetypes.Node{ID: "child", Kind: basetypes.KindType, Name: "Child", ScopeID: "scope"}
	parent := &basetypes.Node{ID: "parent", Kind: basetypes.KindType, Name: "Parent", ScopeID: "scope", FilePath: "pkg/parent.go"}
	edge := &basetypes.Edge{From: child.ID, To: basetypes.ToNode{NodeKind: basetypes.KindType, TypeName: "Parent", IsResolved: false}.InitToNodeID(), Kind: basetypes.EdgeExtends, SourceFile: "pkg/child.go", ResolutionState: basetypes.ResolutionUnresolved}
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{child.ID: child, parent.ID: parent}, nodesByName: map[string][]*basetypes.Node{"Parent": {parent}},
		reachableDirsByFile: map[string]map[string]struct{}{"pkg/child.go": {"pkg": {}}}, scopedTypeParents: make(map[string]map[string]struct{}), typeParents: make(map[string]map[string]struct{}),
	}
	if !New(graph_memory.New()).resolveTypeRelation(ctx, edge, "Parent") {
		t.Fatal("type relation was not resolved")
	}
	if edge.To != parent.ID || edge.ResolutionState != basetypes.ResolutionResolved || len(ctx.pendingReindexes) != 1 {
		t.Fatalf("resolved relation = %#v, reindexes = %#v", edge, ctx.pendingReindexes)
	}
	if _, ok := ctx.scopedTypeParents[child.ID][parent.ID]; !ok {
		t.Fatal("scoped parent relation was not indexed")
	}
}

// TestInferReceiverImportPathUsesCatalogAndImportEdges verifies import-path inference.
func TestInferReceiverImportPathUsesCatalogAndImportEdges(t *testing.T) {
	importEdge := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: "main.go", Meta: map[string]any{basetypes.MetaImportPath: "database/sql"}}
	call := &basetypes.Edge{Kind: basetypes.EdgeCalls, SourceFile: "main.go", To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Query", Language: basetypes.LanguageGo, IsResolved: false}.InitToNodeID()}
	key := importBindingFileKey{filePath: "main.go"}
	ctx := &ResolverContext{edges: []*basetypes.Edge{nil, importEdge}, bindingsByFile: map[importBindingFileKey][]graph_store.ImportBinding{key: {{FilePath: "main.go", ImportPath: "database/sql"}}}}
	if got := New(graph_memory.New()).inferReceiverImportPath(ctx, call, "DB", "Query"); got != "database/sql" {
		t.Fatalf("inferReceiverImportPath() = %q", got)
	}
	call.Meta = map[string]any{basetypes.MetaImportPath: "already/known"}
	if got := New(graph_memory.New()).inferReceiverImportPath(ctx, call, "DB", "Query"); got != "" {
		t.Fatalf("existing import inference = %q", got)
	}
}

// TestReceiverCallableReturnTypeRequiresPrimarySlot prevents one return type from contaminating later result slots.
func TestReceiverCallableReturnTypeRequiresPrimarySlot(t *testing.T) {
	callee := &basetypes.Node{
		PkgName: "net/http",
		Meta:    map[string]any{basetypes.MetaReturnType: "Request"},
	}
	primary := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: 0}}
	secondary := &basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: 1}}
	if got := receiverCallableReturnType(callee, primary); got != "net/http.Request" {
		t.Fatalf("primary return type = %q", got)
	}
	if got := receiverCallableReturnType(callee, secondary); got != "" {
		t.Fatalf("secondary return type must remain unknown, got %q", got)
	}
}

// TestReturnsToCalleeUsesCallsiteNodesAndExternalTargets verifies return-source adaptation.
func TestReturnsToCalleeUsesCallsiteNodesAndExternalTargets(t *testing.T) {
	callee := &basetypes.Node{ID: "callee", Kind: basetypes.KindFunction, Name: "run"}
	binding := &basetypes.Edge{From: "unresolved", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 9}
	call := &basetypes.Edge{From: "caller", To: callee.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 9}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{callee.ID: callee}, callsBySite: buildCallsiteIndex([]*basetypes.Edge{call})}
	if got := New(graph_memory.New()).returnsToCallee(ctx, binding); got != callee {
		t.Fatalf("returnsToCallee(node) = %#v", got)
	}
	externalCall := &basetypes.Edge{From: "caller", Kind: basetypes.EdgeCalls, SourceFile: "other.go", Line: 4,
		To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Open", PkgName: "os", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()}
	externalBinding := &basetypes.Edge{From: "unresolved", Kind: basetypes.EdgeReturnsTo, SourceFile: "other.go", Line: 4}
	ctx.callsBySite = buildCallsiteIndex([]*basetypes.Edge{externalCall})
	if got := New(graph_memory.New()).returnsToCallee(ctx, externalBinding); got == nil || got.Name != "Open" || got.PkgName != "os" {
		t.Fatalf("returnsToCallee(external) = %#v", got)
	}
}

// TestResolveArgOfFromMemberBaseRewritesSource verifies member-base dataflow mutation.
func TestResolveArgOfFromMemberBaseRewritesSource(t *testing.T) {
	graph := graph_memory.New()
	local := &basetypes.Node{ID: "local", Kind: basetypes.KindLocal, Name: "client", FilePath: "main.go", StartLine: 2}
	target := &basetypes.Node{ID: "target", Kind: basetypes.KindParam, Name: "input"}
	for _, node := range []*basetypes.Node{local, target} {
		if err := graph.AddNodeContext(context.Background(), node); err != nil {
			t.Fatal(err)
		}
	}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "client.Send", FilePath: "main.go", IsResolved: false}.InitToNodeID()
	edge := &basetypes.Edge{From: unresolved, To: target.ID, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 5}
	if err := graph.AddEdgeContext(context.Background(), edge); err != nil {
		t.Fatal(err)
	}
	ctx := &ResolverContext{context: context.Background(), nodesByName: map[string][]*basetypes.Node{"client": {local}}}
	if !New(graph).resolveArgOfFromMemberBase(ctx, edge, "client.Send") {
		t.Fatal("member-base source was not rewritten")
	}
	edges, err := graph_store.ReadOutEdgesStrict(context.Background(), graph, local.ID)
	if err != nil || len(edges) != 1 || edges[0].To != target.ID {
		t.Fatalf("rewritten edges = %#v, err = %v", edges, err)
	}
}

// TestSmallDecisionAdapters verifies deterministic import, arity, and directory branches.
func TestSmallDecisionAdapters(t *testing.T) {
	importEdge := &basetypes.Edge{Meta: map[string]any{basetypes.MetaImportedName: "Run"}}
	if importName(importEdge, "fallback") != "Run" || importName(nil, "fallback") != "fallback" {
		t.Fatal("importName() did not preserve explicit and fallback names")
	}
	one := basetypes.ExactArity(1)
	two := basetypes.ExactArity(2)
	function := &basetypes.Node{ID: "one", Kind: basetypes.KindFunction, ArgCount: &one}
	if got := FilterCallCandidatesByArity(&basetypes.Edge{Kind: basetypes.EdgeCalls, ArgCount: &two}, []*basetypes.Node{function}); len(got) != 0 {
		t.Fatalf("FilterCallCandidatesByArity() = %#v", got)
	}
	fileA := &basetypes.Node{ID: "a", FilePath: "src/api/a.go"}
	fileB := &basetypes.Node{ID: "b", FilePath: "test/api/b.go"}
	ctx := &ResolverContext{dirIndex: map[string][]*basetypes.Node{"src/api": {fileA}, "test/api": {fileB}}}
	if got := ctx.findFilesByLastDirComp("api"); len(got) != 2 || got[0] != fileA || got[1] != fileB {
		t.Fatalf("findFilesByLastDirComp() = %#v", got)
	}
}

// TestMatchBuiltinCallRecordsFilteredEvidence verifies low-value builtin orchestration.
func TestMatchBuiltinCallRecordsFilteredEvidence(t *testing.T) {
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: "caller", Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", Language: basetypes.LanguagePython, SystemLayer: basetypes.SystemLayerBuiltin, IsResolved: true}.InitToNodeID()}
	ctx := &ResolverContext{filteredKeys: make(map[basetypes.EdgeKey]struct{})}
	resolver := New(graph_memory.New())
	resolver.SetCallFilter(filter)
	if !resolver.matchBuiltinCall(ctx, edge, basetypes.LanguagePython, basetypes.SystemLayerBuiltin, "", "print", "") {
		t.Fatal("builtin call did not match embedded filter")
	}
	if len(ctx.filteredCalls) != 1 || !resolver.matchBuiltinCall(ctx, edge, basetypes.LanguagePython, basetypes.SystemLayerBuiltin, "", "print", "") || len(ctx.filteredCalls) != 1 {
		t.Fatalf("filtered calls = %#v", ctx.filteredCalls)
	}
}

// TestReceiverLocalNodeSelectsLatestVisibleBinding verifies receiver ownership lookup.
func TestReceiverLocalNodeSelectsLatestVisibleBinding(t *testing.T) {
	first := &basetypes.Node{ID: "first", Kind: basetypes.KindLocal, Name: "client", FilePath: "main.go", StartLine: 2}
	second := &basetypes.Node{ID: "second", Kind: basetypes.KindLocal, Name: "client", FilePath: "main.go", StartLine: 6}
	ownerID := "owner"
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{first.ID: first, second.ID: second},
		inEdgesByNode: map[string][]*basetypes.Edge{ownerID: {
			{From: first.ID, To: ownerID, Kind: basetypes.EdgeMemberOf, Line: 2},
			{From: second.ID, To: ownerID, Kind: basetypes.EdgeMemberOf, Line: 6},
		}},
	}
	call := &basetypes.Edge{From: ownerID, SourceFile: "main.go", Line: 8, Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Send", Language: basetypes.LanguageGo, IsResolved: false}.InitToNodeID()}
	if got := New(graph_memory.New()).receiverLocalNode(ctx, call, "client"); got != second {
		t.Fatalf("receiverLocalNode() = %#v", got)
	}
}

func TestReceiverLocalNodeUsesUniqueParserValueIdentity(t *testing.T) {
	owner := &basetypes.Node{ID: "owner", Kind: basetypes.KindFunction, ScopeID: "scope"}
	client := &basetypes.Node{ID: "client", Kind: basetypes.KindLocal, Name: "client", FilePath: "main.py", ScopeID: "scope", StartLine: 4}
	other := &basetypes.Node{ID: "other", Kind: basetypes.KindLocal, Name: "other", FilePath: "main.py", ScopeID: "scope", StartLine: 5}
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{owner.ID: owner, client.ID: client, other.ID: other}}
	call := &basetypes.Edge{From: owner.ID, SourceFile: "main.py", Line: 8, Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaCallReceiverValues: []string{client.ID}}}
	if got := New(graph_memory.New()).receiverLocalNode(ctx, call, ""); got != client {
		t.Fatalf("exact receiver value = %#v, want client", got)
	}
	call.Meta[basetypes.MetaCallReceiverValues] = []string{client.ID, other.ID}
	if got := New(graph_memory.New()).receiverLocalNode(ctx, call, "client"); got != nil {
		t.Fatalf("ambiguous receiver values selected %#v", got)
	}
}

// TestLocalImportModulePathReadsResolvedModule verifies graph-backed import lookup.
func TestLocalImportModulePathReadsResolvedModule(t *testing.T) {
	graph := graph_memory.New()
	module := &basetypes.Node{ID: "module", Kind: basetypes.KindModule, PkgName: `example\service`}
	if err := graph.AddNodeContext(context.Background(), module); err != nil {
		t.Fatal(err)
	}
	path, err := localImportModulePath(context.Background(), graph, &basetypes.Edge{To: module.ID, Kind: basetypes.EdgeCalls})
	if err != nil || path != "example/service" {
		t.Fatalf("localImportModulePath() = (%q, %v)", path, err)
	}
	if path, err := localImportModulePath(context.Background(), graph, nil); err != nil || path != "" {
		t.Fatalf("nil localImportModulePath() = (%q, %v)", path, err)
	}
}
