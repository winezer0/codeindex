package queryserv

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/typecandidate"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

var (
	testHandleParamID = queryBindingID(basetypes.KindParam, "input", 3)
	testRunParamID    = queryBindingID(basetypes.KindParam, "cmd", 10)
	testHandleLocalID = queryBindingID(basetypes.KindLocal, "tmp", 4)
)

func queryTestUnresolvedTarget(target basetypes.ToNode) *basetypes.ToNode {
	target.ID = target.NativeNodeID()
	return &target
}

func queryBindingID(kind basetypes.NodeKind, name string, line int) string {
	return basetypes.ToNode{NodeKind: kind, Name: name, FilePath: "main.go", StartLine: line, IsResolved: true}.ToNodeID()
}

func TestCodeindexStatusReportsGraphCountsAndCapabilities(t *testing.T) {
	svc := newTestService(t)
	got, err := svc.CodeindexStatus(context.Background())
	if err != nil {
		t.Fatalf("CodeindexStatus: %v", err)
	}
	if !got.Ready {
		t.Fatalf("CodeindexStatus Ready = false, want true")
	}
	if got.State != "ready" {
		t.Fatalf("CodeindexStatus State = %q, want ready", got.State)
	}
	if got.NodeCount != 8 {
		t.Fatalf("NodeCount = %d, want 8", got.NodeCount)
	}
	if got.EdgeCount != 8 {
		t.Fatalf("EdgeCount = %d, want 8", got.EdgeCount)
	}
	if got.FileCount != 1 {
		t.Fatalf("FileCount = %d, want 1", got.FileCount)
	}
	if !got.Capabilities["dataflow_query_engine"] {
		t.Fatalf("dataflow_query_engine capability missing")
	}
}

func TestResolveTypeEvidenceReturnsModesAndDiagnostics(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	source := &basetypes.Node{ID: "value", Kind: basetypes.KindLocal, Language: basetypes.LanguagePython, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{
			Role: basetypes.TypeCandidateValue, Raw: "Declared | Runtime", Annotation: basetypes.TypeAnnotationComposite,
			Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType,
		}},
		basetypes.MetaTypeCandidateCapacity: []basetypes.TypeCandidateCapacityFact{{Provider: "lsp", Role: basetypes.TypeCandidateValue, OriginalCount: 10, RetainedCount: 8, Overflowed: true}},
	}}
	declared := &basetypes.Node{ID: "declared", Kind: basetypes.KindType, Name: "Declared", Language: basetypes.LanguagePython}
	runtime := &basetypes.Node{ID: "runtime", Kind: basetypes.KindType, Name: "Runtime", Language: basetypes.LanguagePython}
	edges := []*basetypes.Edge{
		{From: source.ID, To: declared.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
		{From: source.ID, To: runtime.ID, Kind: basetypes.EdgeTypeCandidate, Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(basetypes.TypeCandidateValue), basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceDataflow}},
	}
	graph.AddBatchContext(ctx, []*basetypes.Node{source, declared, runtime}, edges)
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	all, err := service.ResolveTypeEvidence(ctx, toolscontract.TypeResolutionRequest{SourceID: source.ID, Role: basetypes.TypeCandidateValue})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Candidates) != 2 || len(all.Effective) != 1 || all.Effective[0].Target.ID != declared.ID || len(all.Conflicts) != 1 || len(all.Slots) != 1 || len(all.Capacity) != 1 || !all.Capacity[0].Overflowed || all.UsedFallback {
		t.Fatalf("all type evidence = %#v", all)
	}
	inferred, err := service.ResolveTypeEvidence(ctx, toolscontract.TypeResolutionRequest{SourceID: source.ID, Role: basetypes.TypeCandidateValue, Mode: toolscontract.TypeEvidenceQueryInferred})
	if err != nil || len(inferred.Candidates) != 1 || inferred.Candidates[0].Target.ID != runtime.ID || len(inferred.Conflicts) != 0 {
		t.Fatalf("inferred type evidence = %#v, %v", inferred, err)
	}
	declaredOnly, err := service.ResolveTypeEvidence(ctx, toolscontract.TypeResolutionRequest{SourceID: source.ID, Role: basetypes.TypeCandidateValue, Mode: toolscontract.TypeEvidenceQueryDeclared})
	if err != nil || len(declaredOnly.Candidates) != 1 || declaredOnly.Candidates[0].Target.ID != declared.ID {
		t.Fatalf("declared type evidence = %#v, %v", declaredOnly, err)
	}
	fallbackSource := &basetypes.Node{ID: "parameter", Kind: basetypes.KindParam, Language: basetypes.LanguagePython, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{{Role: basetypes.TypeCandidateParameter, Annotation: basetypes.TypeAnnotationAbsent, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceUnavailable, Source: basetypes.TypeEvidenceSourceFallback}, Reason: basetypes.TypeDecisionMissingAnnotation}},
	}}
	graph.AddNodeContext(ctx, fallbackSource)
	fallbackOnly, err := service.ResolveTypeEvidence(ctx, toolscontract.TypeResolutionRequest{SourceID: fallbackSource.ID, Role: basetypes.TypeCandidateParameter, Mode: toolscontract.TypeEvidenceQueryFallback})
	if err != nil || len(fallbackOnly.Candidates) != 1 || fallbackOnly.Candidates[0].Target.Name != basetypes.TypeNameAny || !fallbackOnly.UsedFallback {
		t.Fatalf("fallback type evidence = %#v, %v", fallbackOnly, err)
	}
}

func TestResolveTypeEvidenceRejectsInvalidSlotAndMode(t *testing.T) {
	service := newTestService(t)
	tests := []toolscontract.TypeResolutionRequest{
		{},
		{SourceID: "value", Role: "unknown"},
		{SourceID: "value", Role: basetypes.TypeCandidateValue, ReturnPosition: 1},
		{SourceID: "value", Role: basetypes.TypeCandidateValue, Mode: "unknown"},
	}
	for _, request := range tests {
		if _, err := service.ResolveTypeEvidence(t.Context(), request); err == nil {
			t.Fatalf("ResolveTypeEvidence(%#v) error = nil", request)
		}
	}
	if _, err := service.ResolveTypeEvidence(t.Context(), toolscontract.TypeResolutionRequest{SourceID: "missing", Role: basetypes.TypeCandidateValue}); !errors.Is(err, toolscontract.ErrNodeNotFound) {
		t.Fatalf("missing source error = %v, want ErrNodeNotFound", err)
	}
}
func TestEdgeInfoExposesOriginEvidenceMetadata(t *testing.T) {
	edge := &basetypes.Edge{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{
			basetypes.MetaFactOrigin:        "enriched_facts",
			basetypes.MetaAnalysisRevision:  "r2",
			basetypes.MetaSemanticSource:    "java-lsp",
			basetypes.MetaResolverReason:    "speculative_dispatch",
			basetypes.MetaDynamicMechanism:  "reflection",
			basetypes.MetaDynamicExpression: `value.MethodByName("Run")`,
			basetypes.MetaDynKey:            "Run",
			basetypes.MetaDynReceiver:       "value",
			basetypes.MetaDynamicKeyKind:    "literal",
			basetypes.MetaCandidateCount:    1,
		},
	}
	got := edgeInfo(edge)
	if got.Origin != basetypes.OriginSpeculative || got.FactOrigin != "enriched_facts" || got.AnalysisRevision != "r2" || got.SemanticSource != "java-lsp" || got.ResolverReason != "speculative_dispatch" || !got.Speculative {
		t.Fatalf("edge info = %+v, want complete origin evidence", got)
	}
	if got.DynamicMechanism != "reflection" || got.DynamicKey != "Run" || got.DynamicReceiver != "value" || got.CandidateCount != 1 {
		t.Fatalf("dynamic edge info = %+v", got)
	}
}
func TestEdgeInfoExposesModuleUnresolvedCandidates(t *testing.T) {
	edge := &basetypes.Edge{
		From: "import", Kind: basetypes.EdgeDependsOnModule,
		Meta: map[string]any{
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{
				CandidateID: "module-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchModuleIdentity, Reason: "same_scope_identity_ambiguous"}},
			}, {CandidateID: "module-b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchModuleIdentity, Reason: "same_scope_identity_ambiguous"}}}},
		},
	}
	edge.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindModule, PkgName: "example.com/missing", Language: basetypes.LanguageGo})
	got := edgeInfo(edge)
	if got.ResolutionState != "unresolved" {
		t.Fatalf("resolution state = %q, want unresolved", got.ResolutionState)
	}
	if len(got.CandidateNodeIDs) != 2 || got.CandidateNodeIDs[0] != "module-a" || got.CandidateNodeIDs[1] != "module-b" {
		t.Fatalf("candidate IDs = %v, want explicit evidence and projection IDs", got.CandidateNodeIDs)
	}
	if len(got.CandidateEvidence) != 2 || got.CandidateEvidence[0].CandidateID != "module-a" {
		t.Fatalf("candidate evidence = %+v, want module-a", got.CandidateEvidence)
	}
}
func TestSearchSymbolsAndGetSymbolContext(t *testing.T) {
	svc := newTestService(t)
	hits, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Handle", Limit: 5})
	if err != nil {
		t.Fatalf("SearchSymbols: %v", err)
	}
	if len(hits) != 1 || hits[0].Node.ID != "main.go::Handle" {
		t.Fatalf("SearchSymbols returned %+v, want Handle", hits)
	}
	assertStringSlice(t, edgeStrings(hits[0].Node.ID, hits[0].OutEdges), []string{
		"main.go::Handle-calls-main.go::RunCommand",
	})
	ctx, err := svc.GetSymbolContext(context.Background(), toolscontract.SymbolContextRequest{Query: "Handle"})
	if err != nil {
		t.Fatalf("GetSymbolContext: %v", err)
	}
	if ctx.Node.ID != "main.go::Handle" {
		t.Fatalf("context node = %q, want Handle", ctx.Node.ID)
	}
	if len(ctx.Callees) != 1 {
		t.Fatalf("callee count = %d, want 1", len(ctx.Callees))
	}
	if len(ctx.DataFlows) == 0 {
		t.Fatalf("expected dataflow evidence in symbol context")
	}
	assertStringSlice(t, nodeIDs(ctx.Callees), []string{"main.go::RunCommand"})
	assertStringSlice(t, edgeStrings(ctx.Node.ID, ctx.DataFlows), []string{
		testHandleParamID + "-value_flow-" + testHandleLocalID,
	})
}
func TestCallsAndFlowCall(t *testing.T) {
	svc := newTestService(t)
	callees, err := svc.FindCallees(context.Background(), toolscontract.CallQueryRequest{Symbol: "main.go::Handle", Depth: 2, Limit: 5})
	if err != nil {
		t.Fatalf("FindCallees: %v", err)
	}
	assertStringSlice(t, nodeIDs(callees.Nodes), []string{
		"main.go::RunCommand",
		"std::os/exec::Command",
	})
	assertStringSlice(t, edgeStrings(callees.Root.ID, callees.Edges), []string{
		"main.go::Handle-calls-main.go::RunCommand",
		"main.go::RunCommand-calls-std::os/exec::Command",
	})
	callers, err := svc.FindCallers(context.Background(), toolscontract.CallQueryRequest{Symbol: "std::os/exec::Command", Depth: 2, Limit: 5})
	if err != nil {
		t.Fatalf("FindCallers: %v", err)
	}
	assertStringSlice(t, nodeIDs(callers.Nodes), []string{
		"main.go::RunCommand",
		"main.go::Handle",
	})
	path, err := svc.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs: []string{"main.go::Handle"},
		TargetIDs: []string{"std::os/exec::Command"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			Limit: 3,
		},
	})
	if err != nil {
		t.Fatalf("TraceCallPath: %v", err)
	}
	if len(path.Paths) != 1 {
		t.Fatalf("path count = %d, want 1", len(path.Paths))
	}
	want := []string{"main.go::Handle", "main.go::RunCommand", "std::os/exec::Command"}
	assertStringSlice(t, path.Paths[0].NodeIDs, want)
	assertStringSlice(t, edgeStrings("", path.Paths[0].Edges), []string{
		"main.go::Handle-calls-main.go::RunCommand",
		"main.go::RunCommand-calls-std::os/exec::Command",
	})
}
func TestGraphQueryReturnsStructuredConfidenceEvidence(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.GraphQuery(context.Background(), toolscontract.GraphQueryRequest{
		QueryType: "find_callees", Symbol: "main.go::Handle", Depth: 2,
		Confidence: toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginLSPResolved}},
	})
	if err != nil {
		t.Fatalf("GraphQuery: %v", err)
	}
	if len(result.Edges) != 0 {
		t.Fatalf("filtered graph edges = %+v, want none", result.Edges)
	}
	result, err = svc.GraphQuery(context.Background(), toolscontract.GraphQueryRequest{
		QueryType: "find_callees", Symbol: "main.go::Handle", Depth: 2,
	})
	if err != nil {
		t.Fatalf("GraphQuery without filter: %v", err)
	}
	if len(result.Edges) == 0 || result.Edges[0].ConfidenceSource != toolscontract.ConfidenceSourceOriginPolicy {
		t.Fatalf("graph edge confidence evidence = %+v", result.Edges)
	}
}
func TestCallQueryUsesOriginConfidenceFilter(t *testing.T) {
	svc := newTestService(t)
	result, err := svc.FindCallees(context.Background(), toolscontract.CallQueryRequest{
		Symbol: "main.go::Handle", Depth: 2, Limit: 5,
		Confidence: toolscontract.ConfidenceFilter{Origins: []string{basetypes.OriginLSPResolved}},
	})
	if err != nil {
		t.Fatalf("FindCallees: %v", err)
	}
	if len(result.Nodes) != 0 || len(result.Edges) != 0 {
		t.Fatalf("filtered callees = %+v, want no AST edges below threshold", result)
	}
}

// TestFindCalleesConvergesRepeatedCallLocations verifies relation coverage rather than occurrence enumeration.
func TestFindCalleesConvergesRepeatedCallLocations(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "source", Kind: basetypes.KindFunction, Name: "source"},
		{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"},
	}, []*basetypes.Edge{
		{From: "source", To: "sink", Kind: basetypes.EdgeCalls, Line: 10},
		{From: "source", To: "sink", Kind: basetypes.EdgeCalls, Line: 20},
	})
	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "source", Depth: 1, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Nodes) != 1 || len(result.Edges) != 1 {
		t.Fatalf("result = %+v, want one node and one covered call relation", result)
	}
}
func TestFindReachableSinksReportsUnresolvedImportBoundary(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	root := &basetypes.Node{ID: "root", Kind: basetypes.KindFunction, Name: "root"}
	handler := &basetypes.Node{ID: "handler", Kind: basetypes.KindFunction, Name: "handler"}
	target := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Command", PkgName: "os/exec", Language: basetypes.LanguageGo})
	graph.AddBatchContext(ctx, []*basetypes.Node{root, handler}, []*basetypes.Edge{
		{From: root.ID, To: handler.ID, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: handler.ID, To: target.ID, UnresolvedTarget: target, Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, ResolutionEvidence: basetypes.EvidenceExplicitImport, Origin: basetypes.OriginASTResolved, Meta: map[string]any{
			basetypes.MetaImportPath: "os/exec", basetypes.MetaImportedName: "Command",
		}},
	})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.FindReachableSinks(ctx, toolscontract.ReachableSinksRequest{Entry: root.ID, SinkPatterns: []string{"os/exec.Command"}, Limit: 5, MaxDepth: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.PotentialFindings) != 1 {
		t.Fatalf("potential findings = %+v", result.PotentialFindings)
	}
	finding := result.PotentialFindings[0]
	if len(finding.Path.NodeIDs) != 2 || finding.Path.NodeIDs[1] != handler.ID {
		t.Fatalf("path prefix = %+v", finding.Path)
	}
	if finding.Sink.ImportPath != "os/exec" || finding.Sink.ImportedName != "Command" {
		t.Fatalf("sink = %+v", finding.Sink)
	}
	if len(finding.Path.Edges) != 2 || finding.Path.Edges[1].To != target.ToNodeID() {
		t.Fatalf("boundary edge = %+v", finding.Path.Edges)
	}
	wantBoundaryConfidence := basetypes.OriginScore(basetypes.OriginASTResolved)
	if finding.Path.Confidence != wantBoundaryConfidence {
		t.Fatalf("path confidence = %v, want boundary origin score %v", finding.Path.Confidence, wantBoundaryConfidence)
	}
	if finding.Sink.Confidence != 0.9 {
		t.Fatalf("sink confidence = %v, want edge confidence 0.9", finding.Sink.Confidence)
	}
}
func TestFindReachableSinksPropagatesCandidateToSink(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	unknown := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Unknown", IsResolved: false})
	graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, Name: "root"},
		{ID: "candidate", Kind: basetypes.KindFunction, Name: "candidate"},
		{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"},
	}, []*basetypes.Edge{
		{From: "root", To: unknown.ID, UnresolvedTarget: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred,
			Meta: map[string]any{basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchImportPath, ResolutionEvidence: basetypes.EvidenceExplicitImport, Reason: "test", ImportPath: "pkg"}}}}}},
		{From: "candidate", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.FindReachableSinks(ctx, toolscontract.ReachableSinksRequest{Entry: "root", SinkPatterns: []string{"sink"}, Limit: 5, MaxDepth: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || result.Paths[0].State != "potential" || len(result.Paths[0].NodeIDs) != 3 {
		t.Fatalf("paths = %+v, want one potential candidate path", result.Paths)
	}
}

func TestFindReachableSinksKeepsDynamicTypeConflictAsPotentialPath(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	unknown := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Run", IsResolved: false})
	receiver := &basetypes.Node{ID: "receiver", Kind: basetypes.KindLocal, Language: basetypes.LanguageJavaScript, Meta: map[string]any{
		basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{},
	}}
	typeA := &basetypes.Node{ID: "type-a", Kind: basetypes.KindType, Name: "A", Language: basetypes.LanguageJavaScript}
	typeB := &basetypes.Node{ID: "type-b", Kind: basetypes.KindType, Name: "B", Language: basetypes.LanguageJavaScript}
	graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, Name: "root"}, receiver, typeA, typeB,
		{ID: "candidate-a", Kind: basetypes.KindMethod, Name: "Run"},
		{ID: "candidate-b", Kind: basetypes.KindMethod, Name: "Run"},
		{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"},
	}, []*basetypes.Edge{
		{From: receiver.ID, To: typeA.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
		{From: receiver.ID, To: typeB.ID, Kind: basetypes.EdgeTypedAs, Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceDeclared), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceASTAnnotation}},
		{From: "root", To: unknown.ID, UnresolvedTarget: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferred, Meta: map[string]any{
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{
				{CandidateID: "candidate-a", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchReceiverType, ResolutionEvidence: basetypes.EvidenceReceiverType, Reason: "conflicting receiver type A"}}},
				{CandidateID: "candidate-b", Supports: []basetypes.CandidateSupport{{MatchType: basetypes.CandidateMatchReceiverType, ResolutionEvidence: basetypes.EvidenceReceiverType, Reason: "conflicting receiver type B"}}},
			},
		}},
		{From: "candidate-a", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
		{From: "candidate-b", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	})

	resolution, err := typecandidate.ResolveEffectiveType(ctx, graph, receiver.ID, basetypes.TypeCandidateReceiver, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolution.Conflicts) != 1 || len(resolution.Effective) != 2 {
		t.Fatalf("receiver resolution = %#v, want two conflicting effective candidates", resolution)
	}
	if _, ok := typecandidate.SelectUniqueEffectiveType(resolution, typecandidate.CanonicalTypeKey); ok {
		t.Fatal("conflicting receiver types must not be upgraded to a unique type")
	}

	service, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.FindReachableSinks(ctx, toolscontract.ReachableSinksRequest{Entry: "root", SinkPatterns: []string{"sink"}, Limit: 5, MaxDepth: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) != 1 || len(result.PotentialFindings) != 0 {
		t.Fatalf("result = %+v, want one potential path and no confirmed path", result)
	}
	if result.Paths[0].State != "potential" || len(result.Paths[0].NodeIDs) != 3 {
		t.Fatalf("path = %+v, want one possible candidate path", result.Paths[0])
	}
	// The caller requests one path for two possible branches. Retain the type
	// conflict and explicitly report the omitted alternative under that limit.
	if len(result.Gaps) != 2 || len(result.Gaps[0].CandidateNodeIDs) != 2 ||
		result.Gaps[1].Code != graphquery.TruncationPathBudget || !result.Gaps[1].Truncated {
		t.Fatalf("gaps = %+v, want unresolved candidates and an explicit path-budget gap", result.Gaps)
	}
}

func TestFindCalleesReportsUnresolvedBoundary(t *testing.T) {
	ctx := context.Background()
	target := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Command", PkgName: "os/exec", Language: basetypes.LanguageGo})
	graph := graph_memory.New()
	graph.AddBatchContext(ctx, []*basetypes.Node{{ID: "root", Kind: basetypes.KindFunction, Name: "root"}}, []*basetypes.Edge{{
		From: "root", To: target.ID, UnresolvedTarget: target, Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionUnresolved, ResolutionEvidence: basetypes.EvidenceExplicitImport,
		Meta: map[string]any{basetypes.MetaImportPath: "os/exec", basetypes.MetaImportedName: "Command"},
	}})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "root", Depth: 1, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Nodes) != 0 || len(result.Boundaries) != 1 {
		t.Fatalf("result = %+v, want one unresolved boundary and no concrete callee", result)
	}
	if result.Boundaries[0].ImportPath != "os/exec" || result.Boundaries[0].ImportedName != "Command" {
		t.Fatalf("boundary = %+v", result.Boundaries[0])
	}
}
func TestFindCalleesExpandsDynamicCandidatesOnlyWhenRequested(t *testing.T) {
	ctx := context.Background()
	unknown := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false})
	graph := graph_memory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, Name: "root"},
		{ID: "candidate", Kind: basetypes.KindFunction, Name: "Run"},
		{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"},
	}, []*basetypes.Edge{{
		From: "root", To: unknown.ID, UnresolvedTarget: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{
			basetypes.MetaDynamicMechanism:  string(basetypes.DynamicMechanismReflection),
			basetypes.MetaDynamicExpression: `reflect("Run")`,
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{Origin: basetypes.OriginSpeculative, MatchType: basetypes.CandidateMatchDynamicDispatch, ResolutionEvidence: basetypes.EvidenceHeuristic, Reason: basetypes.ResolverReasonSpeculativeDispatch}}}},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	without, err := svc.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "root", Depth: 1, Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(without.Nodes) != 0 {
		t.Fatalf("default dynamic nodes = %+v, want none", without.Nodes)
	}
	with, err := svc.FindCallees(ctx, toolscontract.CallQueryRequest{Symbol: "root", Depth: 1, Limit: 5, IncludeDynamicCandidates: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(with.Nodes) != 1 || with.Nodes[0].ID != "candidate" || len(with.Edges) != 1 {
		t.Fatalf("dynamic candidates = %+v, want one candidate branch", with)
	}
}
func TestFlowCallExpandsDynamicCandidatesOnlyWhenRequested(t *testing.T) {
	ctx := context.Background()
	unknown := queryTestUnresolvedTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false})
	graph := graph_memory.New()
	if err := graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "root", Kind: basetypes.KindFunction, Name: "root"},
		{ID: "candidate", Kind: basetypes.KindFunction, Name: "Run"},
		{ID: "sink", Kind: basetypes.KindFunction, Name: "sink"},
	}, []*basetypes.Edge{
		{From: "root", To: unknown.ID, UnresolvedTarget: unknown, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative, Meta: map[string]any{
			basetypes.MetaDynamicMechanism:  string(basetypes.DynamicMechanismReflection),
			basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "candidate", Supports: []basetypes.CandidateSupport{{Origin: basetypes.OriginSpeculative, MatchType: basetypes.CandidateMatchDynamicDispatch, ResolutionEvidence: basetypes.EvidenceHeuristic, Reason: basetypes.ResolverReasonSpeculativeDispatch}}}},
		}},
		{From: "candidate", To: "sink", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved},
	}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(graph)
	if err != nil {
		t.Fatal(err)
	}
	without, err := svc.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"root"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 3,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(without.Paths) != 0 {
		t.Fatalf("default dynamic paths = %#v, want none", without.Paths)
	}
	with, err := svc.QueryFlowPaths(ctx, toolscontract.FlowPathRequest{
		SourceIDs: []string{"root"},
		TargetIDs: []string{"sink"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth:                 3,
			IncludeDynamicCandidates: true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(with.Paths) != 1 || len(with.Paths[0].NodeIDs) != 3 || with.Paths[0].NodeIDs[1] != "candidate" {
		t.Fatalf("dynamic paths = %#v, result = %#v, want candidate projection", with.Paths, with)
	}
}
func TestFlowCallIncludesDispatchByDefault(t *testing.T) {
	graph := graph_memory.New()
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		{ID: "caller", Kind: basetypes.KindFunction},
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Runner"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "ConcreteRunner"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"},
	}, []*basetypes.Edge{
		{From: "caller", To: "iface-method", Kind: basetypes.EdgeCalls},
		{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements},
		{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf},
		{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf},
	})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	result, err := svc.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs: []string{"caller"},
		TargetIDs: []string{"impl-method"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 3,
			Limit:    2,
		},
	})
	if err != nil || len(result.Paths) != 1 || len(result.Paths[0].Edges) != 2 {
		t.Fatalf("default dispatch result = %+v, err=%v", result, err)
	}
}
func TestFlowCallCachesDispatchProjectionByRevision(t *testing.T) {
	graph := &dispatchCountingGraph{Graph: graph_memory.New()}
	graph.AddBatchContext(context.Background(), []*basetypes.Node{
		{ID: "caller", Kind: basetypes.KindFunction},
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Runner"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "ConcreteRunner"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"},
	}, []*basetypes.Edge{
		{From: "caller", To: "iface-method", Kind: basetypes.EdgeCalls},
		{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements},
		{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf},
		{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf},
	})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	req := toolscontract.FlowPathRequest{
		SourceIDs: []string{"caller"},
		TargetIDs: []string{"impl-method"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 3,
			Limit:    1,
		},
	}
	for i := 0; i < 2; i++ {
		if result, traceErr := svc.QueryFlowPaths(context.Background(), req); traceErr != nil || len(result.Paths) != 1 {
			t.Fatalf("TraceCallPath(%d) = %+v, err=%v", i, result, traceErr)
		}
	}
	if graph.dispatchSnapshots != 1 || graph.nodeSnapshots != 0 || graph.edgeSnapshots != 0 {
		t.Fatalf("projection snapshots = dispatch:%d nodes:%d edges:%d, want one focused build", graph.dispatchSnapshots, graph.nodeSnapshots, graph.edgeSnapshots)
	}
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "new-method", Kind: basetypes.KindMethod, Name: "Run"})
	if _, err := svc.QueryFlowPaths(context.Background(), req); err != nil {
		t.Fatalf("TraceCallPath after projection revision: %v", err)
	}
	if graph.dispatchSnapshots != 2 {
		t.Fatalf("projection snapshots after revision = %d, want rebuild", graph.dispatchSnapshots)
	}
	evidence := &basetypes.Edge{From: "caller", To: "impl-method", Kind: basetypes.EdgeReferences}
	graph.AddEdgeContext(context.Background(), evidence)
	if _, err := svc.QueryFlowPaths(context.Background(), req); err != nil {
		t.Fatalf("TraceCallPath after evidence edge: %v", err)
	}
	if graph.dispatchSnapshots != 3 {
		t.Fatalf("projection snapshots after evidence edge = %d, want rebuild", graph.dispatchSnapshots)
	}
	graph.SetEdgeProvenanceContext(context.Background(), evidence, basetypes.OriginASTResolved)
	if _, err := svc.QueryFlowPaths(context.Background(), req); err != nil {
		t.Fatalf("TraceCallPath after evidence provenance: %v", err)
	}
	if graph.dispatchSnapshots != 4 {
		t.Fatalf("projection snapshots after provenance = %d, want rebuild", graph.dispatchSnapshots)
	}
}
func TestFlowCallRefreshesDispatchAfterImplementsMutation(t *testing.T) {
	ctx := context.Background()
	graph := graph_memory.New()
	graph.AddBatchContext(ctx, []*basetypes.Node{
		{ID: "caller", Kind: basetypes.KindFunction},
		{ID: "iface-type", Kind: basetypes.KindType, Name: "Runner"},
		{ID: "impl-type", Kind: basetypes.KindType, Name: "ConcreteRunner"},
		{ID: "iface-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner"},
		{ID: "impl-method", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ConcreteRunner"},
	}, []*basetypes.Edge{
		{From: "caller", To: "iface-method", Kind: basetypes.EdgeCalls},
		{From: "impl-method", To: "impl-type", Kind: basetypes.EdgeMemberOf},
		{From: "iface-method", To: "iface-type", Kind: basetypes.EdgeMemberOf},
	})
	svc, err := NewService(graph)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	req := toolscontract.FlowPathRequest{
		SourceIDs: []string{"caller"},
		TargetIDs: []string{"impl-method"},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall,
			MaxDepth: 3,
			Limit:    1,
		},
	}
	before, err := svc.QueryFlowPaths(ctx, req)
	if err != nil || len(before.Paths) != 0 {
		t.Fatalf("TraceCallPath before Implements = %+v, err=%v", before, err)
	}
	graph.AddEdgeContext(ctx, &basetypes.Edge{From: "impl-type", To: "iface-type", Kind: basetypes.EdgeImplements})
	after, err := svc.QueryFlowPaths(ctx, req)
	if err != nil || len(after.Paths) != 1 {
		t.Fatalf("TraceCallPath after Implements = %+v, err=%v", after, err)
	}
}

type dispatchCountingGraph struct {
	*graph_memory.Graph
	nodeSnapshots     int
	edgeSnapshots     int
	dispatchSnapshots int
}

func (g *dispatchCountingGraph) MethodDispatchInputsContext(ctx context.Context) ([]*basetypes.Node, []*basetypes.Edge, error) {
	g.dispatchSnapshots++
	return g.Graph.MethodDispatchInputsContext(ctx)
}

func (g *dispatchCountingGraph) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	g.nodeSnapshots++
	return g.Graph.AllNodesContext(ctx)
}
func (g *dispatchCountingGraph) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	g.edgeSnapshots++
	return g.Graph.AllEdgesContext(ctx)
}
func TestFileSummaryAndFlow(t *testing.T) {
	svc := newTestService(t)
	summary, err := svc.GetFileSummary(context.Background(), toolscontract.FileSummaryRequest{FilePath: "main.go"})
	if err != nil {
		t.Fatalf("GetFileSummary: %v", err)
	}
	if len(summary.Symbols) != 6 {
		t.Fatalf("summary symbols = %d, want 6", len(summary.Symbols))
	}
	expectedSymbols := []string{
		testHandleLocalID,
		testRunParamID,
		testHandleParamID,
		"main.go::Handle",
		"main.go::RunCommand",
		"main.go::Safe",
	}
	slices.Sort(expectedSymbols)
	assertStringSlice(t, nodeIDs(summary.Symbols), expectedSymbols)
	assertStringSlice(t, edgeStrings("", summary.Calls), []string{
		"main.go::Handle-calls-main.go::RunCommand",
		"main.go::RunCommand-calls-std::os/exec::Command",
	})
	expectedFlows := []string{
		testHandleLocalID + "-arg_of-" + testRunParamID,
		testHandleParamID + "-value_flow-" + testHandleLocalID,
	}
	slices.Sort(expectedFlows)
	assertStringSlice(t, edgeStrings("", summary.DataFlows), expectedFlows)
	flow, err := svc.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs:        []string{testHandleParamID},
		TargetIDs:        []string{testRunParamID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData},
	})
	if err != nil {
		t.Fatalf("QueryFlowPaths: %v", err)
	}
	if len(flow.Paths) != 1 {
		t.Fatalf("flow paths = %d, want 1", len(flow.Paths))
	}
	assertStringSlice(t, flow.Paths[0].NodeIDs, []string{
		testHandleParamID,
		testHandleLocalID,
		testRunParamID,
	})
	paths, err := svc.QueryFlowPaths(context.Background(), toolscontract.FlowPathRequest{
		SourceIDs:        []string{testHandleParamID, testHandleParamID},
		TargetIDs:        []string{testRunParamID},
		FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData},
	})
	if err != nil {
		t.Fatalf("QueryFlowPaths: %v", err)
	}
	if paths.Truncated || len(paths.Paths) != 1 || paths.ScannedEdges == 0 {
		t.Fatalf("dataflow paths = %+v, want one complete bounded path", paths)
	}
	assertStringSlice(t, paths.Paths[0].NodeIDs, []string{
		testHandleParamID,
		testHandleLocalID,
		testRunParamID,
	})
}
func TestServiceValidationErrors(t *testing.T) {
	if _, err := NewService(nil); !errors.Is(err, toolscontract.ErrNilStore) {
		t.Fatalf("NewService(nil) err = %v, want toolscontract.ErrNilStore", err)
	}
	svc := newTestService(t)
	if _, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{}); !errors.Is(err, toolscontract.ErrEmptyQuery) {
		t.Fatalf("SearchSymbols empty err = %v, want toolscontract.ErrEmptyQuery", err)
	}
	if _, err := svc.GetSymbolContext(context.Background(), toolscontract.SymbolContextRequest{Query: "missing"}); !errors.Is(err, toolscontract.ErrNodeNotFound) {
		t.Fatalf("GetSymbolContext missing err = %v, want toolscontract.ErrNodeNotFound", err)
	}
}
func TestSearchSymbolsLanguageFilter(t *testing.T) {
	svc := newTestService(t)
	t.Run("matching language returns results", func(t *testing.T) {
		hits, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Handle", Language: "go"})
		if err != nil {
			t.Fatalf("SearchSymbols: %v", err)
		}
		if len(hits) != 1 {
			t.Fatalf("hits = %d, want 1", len(hits))
		}
		if hits[0].Node.ID != "main.go::Handle" {
			t.Fatalf("hit ID = %q, want main.go::Handle", hits[0].Node.ID)
		}
	})
	t.Run("non-matching language returns empty", func(t *testing.T) {
		hits, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Handle", Language: "python"})
		if err != nil {
			t.Fatalf("SearchSymbols: %v", err)
		}
		if len(hits) != 0 {
			t.Fatalf("hits = %d, want 0 for non-matching language", len(hits))
		}
	})
	t.Run("empty language returns all", func(t *testing.T) {
		hits, err := svc.SearchSymbols(context.Background(), toolscontract.SearchSymbolsRequest{Query: "Handle", Language: ""})
		if err != nil {
			t.Fatalf("SearchSymbols: %v", err)
		}
		if len(hits) != 1 {
			t.Fatalf("hits = %d, want 1", len(hits))
		}
	})
}
func newTestService(t *testing.T) *Service {
	t.Helper()
	g := graph_memory.New()
	g.AddBatchContext(context.Background(), testNodes(), testEdges())
	svc, err := NewService(g)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc
}
func testNodes() []*basetypes.Node {
	return []*basetypes.Node{
		node("main.go", basetypes.KindFile, "main.go", "main.go", 1),
		node("main.go::Handle", basetypes.KindFunction, "Handle", "main.go", 3),
		node("main.go::RunCommand", basetypes.KindFunction, "RunCommand", "main.go", 10),
		node(testHandleParamID, basetypes.KindParam, "input", "main.go", 3),
		node(testRunParamID, basetypes.KindParam, "cmd", "main.go", 10),
		node(testHandleLocalID, basetypes.KindLocal, "tmp", "main.go", 4),
		node("std::os/exec::Command", basetypes.KindFunction, "Command", "stdlib.go", 1),
		node("main.go::Safe", basetypes.KindFunction, "Safe", "main.go", 20),
	}
}
func testEdges() []*basetypes.Edge {
	return []*basetypes.Edge{
		edge("main.go", "main.go::Handle", basetypes.EdgeDefines, 3),
		edge("main.go", "main.go::RunCommand", basetypes.EdgeDefines, 10),
		edge("main.go::Handle", "main.go::RunCommand", basetypes.EdgeCalls, 5),
		edge("main.go::RunCommand", "std::os/exec::Command", basetypes.EdgeCalls, 12),
		edge(testHandleParamID, "main.go::Handle", basetypes.EdgeParamOf, 3),
		edge(testRunParamID, "main.go::RunCommand", basetypes.EdgeParamOf, 10),
		edge(testHandleParamID, testHandleLocalID, basetypes.EdgeValueFlow, 4),
		edge(testHandleLocalID, testRunParamID, basetypes.EdgeArgOf, 5),
	}
}
func node(id string, kind basetypes.NodeKind, name, file string, line int) *basetypes.Node {
	n := &basetypes.Node{
		ID:        id,
		Kind:      kind,
		Name:      name,
		FilePath:  file,
		StartLine: line,
		EndLine:   line,
		Language:  "go",
	}
	if kind == basetypes.KindFunction && name == "main" {
		n.PkgName = "main"
		n.ArgCount = basetypes.ArityPtr(basetypes.ExactArity(0))
		n.Meta = map[string]any{basetypes.MetaSignature: "func main()"}
	}
	return n
}
func edge(from, to string, kind basetypes.EdgeKind, line int) *basetypes.Edge {
	return &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       kind,
		SourceFile: "main.go",
		Line:       line,
		Origin:     basetypes.OriginASTResolved,
	}
}
func assertStringSlice(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d: got %v", len(got), len(want), got)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("item %d = %q, want %q: got %v", i, got[i], want[i], got)
		}
	}
}
func nodeIDs(nodes []toolscontract.NodeInfo) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.ID)
	}
	return out
}
func edgeStrings(_ string, edges []toolscontract.EdgeInfo) []string {
	out := make([]string, 0, len(edges))
	for _, e := range edges {
		out = append(out, e.From+"-"+string(e.Kind)+"-"+e.To)
	}
	return out
}
