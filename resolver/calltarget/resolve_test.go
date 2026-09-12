package calltarget

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/enrich/importlink"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver/resolution"
	"github.com/winezer0/codeindex/resolver/resolutionmetrics"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/dynamicdispatch"
)

func mustResolveAll(t *testing.T, r *Resolver) int {
	t.Helper()
	result, err := r.ResolveAllResult(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return result.Resolved
}
func mustBuildResolverContext(t *testing.T, ctx context.Context, g graph_store.Store) *ResolverContext {
	t.Helper()
	got, err := buildResolverContext(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func TestResolveAllRejectsNilContext(t *testing.T) {
	_, err := New(graph_memory.New()).ResolveAllResult(nil)
	if !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatalf("ResolveAll(nil) error = %v, want ErrNilContext", err)
	}
}

// TestResolveAllResultSerializesSharedResolverRuns verifies invocation-local metrics on one Resolver instance.
func TestResolveAllResultSerializesSharedResolverRuns(t *testing.T) {
	r := New(graph_memory.New())
	results := make([]RunResult, 2)
	errors := make([]error, 2)
	var wait sync.WaitGroup
	for index := range results {
		wait.Add(1)
		go func() {
			defer wait.Done()
			results[index], errors[index] = r.ResolveAllResult(context.Background())
		}()
	}
	wait.Wait()
	for index, err := range errors {
		if err != nil {
			t.Fatalf("run %d failed: %v", index, err)
		}
		if results[index].Metrics.CandidateSources == nil {
			t.Fatalf("run %d returned incomplete metrics: %#v", index, results[index])
		}
	}
}

// TestResolutionMetricsSummarizeCandidateCost verifies outcome and bounded metadata accounting.
func TestResolutionMetricsSummarizeCandidateCost(t *testing.T) {
	edges := []*basetypes.Edge{
		{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionResolved, ResolutionEvidence: basetypes.EvidenceExplicitImport},
		{Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionAmbiguous, ResolutionEvidence: basetypes.EvidenceReceiverType | basetypes.EvidenceWorkspaceIndex, Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"a", "long"}}},
		{Kind: basetypes.EdgeDefines, ResolutionState: basetypes.ResolutionResolved},
	}
	metrics := resolutionmetrics.Summarize(edges, time.Second)
	if metrics.Edges != 2 || metrics.Resolved != 1 || metrics.Ambiguous != 1 {
		t.Fatalf("unexpected outcome metrics: %#v", metrics)
	}
	if metrics.CandidateEdges != 1 || metrics.CandidateCount != 2 || metrics.MaxCandidates != 2 || metrics.CandidateMetadataBytes == 0 {
		t.Fatalf("unexpected candidate metrics: %#v", metrics)
	}
	if metrics.ImportEvidenceEdges != 1 || metrics.ReceiverEvidenceEdges != 1 || metrics.WorkspaceEvidenceEdges != 1 || metrics.ResolutionDuration != time.Second {
		t.Fatalf("unexpected evidence metrics: %#v", metrics)
	}
}

// TestResolutionMetricsClassifyLatePassCandidates verifies dynamic and cross-repository reporting.
func TestResolutionMetricsClassifyLatePassCandidates(t *testing.T) {
	dynamic := &basetypes.Edge{
		Kind: basetypes.EdgeCalls, ResolutionState: basetypes.ResolutionAmbiguous,
		Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"first", "second"}, basetypes.MetaCandidateCount: 2},
	}
	dynamicdispatch.StampFact(dynamic, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "run", KeyKind: basetypes.DynamicKeyLiteral})
	truncated := &basetypes.Edge{Kind: basetypes.EdgeCalls, Meta: map[string]any{
		basetypes.MetaCandidateCount: 41, basetypes.MetaCandidateStatus: basetypes.CandidateStatusTruncated,
	}}
	dynamicdispatch.StampFact(truncated, basetypes.DynamicCallFact{Mechanism: basetypes.DynamicMechanismReflection, Key: "run", KeyKind: basetypes.DynamicKeyLiteral})
	crossRepo := &basetypes.Edge{
		Kind: basetypes.EdgeCalls,
		Meta: map[string]any{basetypes.MetaCandidateIDs: []string{"repo/service.Run"}, basetypes.MetaCandidateCount: 1, basetypes.MetaCandidateSource: "crossrepo_call_workspace"},
	}
	conflict := &basetypes.Edge{Kind: basetypes.EdgeCalls, Meta: map[string]any{
		basetypes.MetaCandidateStatus: basetypes.CandidateStatusConflict,
	}}
	metrics := resolutionmetrics.Summarize([]*basetypes.Edge{dynamic, truncated, crossRepo, conflict}, 0)
	if metrics.DynamicEdges != 2 || metrics.DynamicCandidateEdges != 1 || metrics.DynamicTruncatedEdges != 1 ||
		metrics.CandidateTruncatedEdges != 1 || metrics.CandidateConflictEdges != 1 {
		t.Fatalf("dynamic metrics = %#v", metrics)
	}
	if metrics.CrossRepoCandidateEdges != 1 || metrics.CandidateEdges != 2 || metrics.CandidateCount != 3 {
		t.Fatalf("cross-repository metrics = %#v", metrics)
	}
}

// TestNewResolutionRequestCarriesProviderConstraints verifies the runtime hand-off is complete.
func TestNewResolutionRequestCarriesProviderConstraints(t *testing.T) {
	caller := &basetypes.Node{
		ID: "caller", Kind: basetypes.KindMethod, PkgName: "app/controller", FilePath: "src/controller.ts",
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope",
	}
	edge := &basetypes.Edge{
		From: caller.ID, SourceFile: caller.FilePath, Kind: basetypes.EdgeCalls,
		To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "create", IsResolved: false}.ToNodeID(),
		Meta: map[string]any{
			basetypes.MetaReceiverType: "UserService", basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped,
			basetypes.MetaImportPath: "./service",
		},
	}
	key := importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{caller.ID: caller},
		importAliasesByFile: map[importBindingFileKey]map[string]importedSymbol{
			key: {"create": {
				localName: "create", name: "create",
				declaredPackageName: "service", targetFileID: "service-file", bindingKind: "named",
				resolutionSource: "parser", origin: basetypes.OriginASTResolved,
				moduleClass: basetypes.ModuleLocalProject, resolutionState: basetypes.ResolutionResolved,
			}},
		},
	}
	request := newResolutionRequest(ctx, edge)
	if request.Caller != caller || request.Scope.PackageName != caller.PkgName || request.Receiver.TypeName != "UserService" {
		t.Fatalf("request constraints = %#v", request)
	}
	wantImport := resolution.ImportConstraint{
		LocalName: "create", ImportedName: "create", ImportPath: "./service",
		DeclaredPackageName: "service", TargetFileID: "service-file", BindingKind: "named",
		ResolutionSource: "parser", Origin: basetypes.OriginASTResolved,
		ModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved,
	}
	if request.Import == nil || *request.Import != wantImport {
		t.Fatalf("request import = %#v, want %#v", request.Import, wantImport)
	}
	imported, ok := importedSymbolFromRequest(request)
	if !ok || imported.localName != "create" || imported.name != "create" || imported.targetFileID != "service-file" ||
		imported.bindingKind != "named" || imported.resolutionSource != "parser" {
		t.Fatalf("imported symbol = %#v, ok = %v", imported, ok)
	}
}
func TestResolveAllDoesNotFilterFileBackedBuiltinCandidate(t *testing.T) {
	ctx := context.Background()
	g := newTestStore()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.py", Language: basetypes.LanguagePython}
	edge := &basetypes.Edge{
		From: "caller",
		To: basetypes.ToNode{
			NodeKind: basetypes.KindFunction, Name: "print", PkgName: "app", Language: basetypes.LanguagePython,
			FilePath: "main.py", IsResolved: false,
		}.ToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.py", Line: 3,
	}
	if err := g.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	r := New(g)
	if _, err := r.ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	if stats := r.TakeCallFilterStats(); stats.FilteredCallsTotal != 0 {
		t.Fatalf("filtered local builtin candidate: %#v", stats)
	}
	if edges := graph_testutil.OutEdges(t, ctx, g, "caller"); len(edges) != 1 {
		t.Fatalf("local builtin candidate edge was removed: %#v", edges)
	}
}
func mustResolveEdge(t *testing.T, r *Resolver, ctx *ResolverContext, edge *basetypes.Edge) bool {
	t.Helper()
	got, err := r.resolveEdge(ctx, edge)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func makeNode(id string, kind basetypes.NodeKind, name, filePath, pkg string) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: kind, Name: name, FilePath: filePath, PkgName: pkg,
		UnitID: "test\x00" + pkg, UnitKind: basetypes.CodeUnitKindPackage,
	}
}

// canonicalScopedNode initializes the persisted identity after scope fields are populated.
func canonicalScopedNode(node *basetypes.Node) *basetypes.Node {
	if node != nil {
		node.InitNodeID()
	}
	return node
}
func makeEdge(from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: kind}
}
func receiverTypeMeta(typeName string) map[string]any {
	return map[string]any{
		basetypes.MetaReceiverType:     typeName,
		basetypes.MetaReceiverEvidence: basetypes.ReceiverEvidenceTyped,
	}
}
func unresolvedTestID(name string) string {
	return basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: name, IsResolved: false}.ToNodeID()
}
func newTestStore() *graph_memory.Graph {
	return graph_memory.New()
}

type resolverTestImport struct {
	filePath     string
	language     string
	importPath   string
	localName    string
	importedName string
	bindingKind  string
	moduleClass  basetypes.ModuleClass
	targetUnitID string
}

func persistResolverTestImport(t *testing.T, store *graph_memory.Graph, input resolverTestImport) {
	t.Helper()
	codeScope := testResolverImportScope(t, "workspace", "repo", ".")
	fileNode := canonicalScopedNode(&basetypes.Node{Kind: basetypes.KindFile, Name: input.filePath, FilePath: input.filePath, Language: input.language, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID})
	require.NoError(t, store.AddNodeContext(context.Background(), fileNode))
	binding := graph_store.ImportBinding{
		WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID,
		FilePath: input.filePath, Language: input.language, ImportPath: input.importPath,
		LocalName: input.localName, ImportedName: input.importedName, BindingKind: input.bindingKind,
		ModuleClass: input.moduleClass, TargetUnitID: input.targetUnitID,
		ResolutionSource: basetypes.ImportBindingSourceParserHeuristic,
	}
	if input.targetUnitID != "" {
		binding.ResolutionState = basetypes.ResolutionResolved
	}
	require.NoError(t, store.ReplaceImportBindingsInScopeContext(context.Background(), codeScope, input.filePath, []graph_store.ImportBinding{binding}))
}
func findEdge(store *graph_memory.Graph, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), store, from) {
		if e != nil && e.To == to && e.Kind == kind {
			return e
		}
	}
	return nil
}
func findCallEdge(store *graph_memory.Graph, from string) *basetypes.Edge {
	for _, e := range graph_testutil.OutEdgesNoT(context.Background(), store, from) {
		if e != nil && e.Kind == basetypes.EdgeCalls {
			return e
		}
	}
	return nil
}
func TestResolveByName_SamePackage(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "pkg_a/handler.go", "pkg_a"),
			makeNode("fn_a", basetypes.KindFunction, "Process", "pkg_a/process.go", "pkg_a"),
			makeNode("fn_b", basetypes.KindFunction, "Process", "pkg_b/process.go", "pkg_b"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected 1 resolution, got %d", count)
	}
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || resolved.To != "fn_a" {
		t.Fatalf("same-package target = %v, want fn_a", resolved)
	}
}
func TestResolveRouteDispatchUnresolvedTarget(t *testing.T) {
	store := newTestStore()
	route := makeNode("route-contract", basetypes.KindContract, "http::GET::/users", "routes.go", "")
	handler := makeNode("handler", basetypes.KindFunction, "GetUsers", "handlers.go", "")
	edge := makeEdge(
		route.ID,
		basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "GetUsers", IsResolved: false}.ToNodeID(),
		basetypes.EdgeRouteToHandler,
	)
	err := store.AddBatchContext(context.Background(), []*basetypes.Node{route, handler}, []*basetypes.Edge{edge})
	if !errors.Is(err, graph_store.ErrProjectionEdgePersistence) {
		t.Fatalf("error = %v", err)
	}
}

// TestResolveByName_ExactResolutionClearsParserMeta verifies that exact resolution clears stale parser markers.
func TestResolveByName_ExactResolutionClearsParserMeta(t *testing.T) {
	store := newTestStore()
	edge := makeEdge(
		"fn_caller",
		basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Process", IsResolved: false}.ToNodeID(),
		basetypes.EdgeCalls,
	)
	edge.Meta = map[string]any{
		basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
	}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "pkg_a/handler.go", "pkg_a"),
			makeNode("fn_target", basetypes.KindFunction, "Process", "pkg_a/process.go", "pkg_a"),
		},
		[]*basetypes.Edge{edge},
	)
	if count := mustResolveAll(t, New(store)); count != 1 {
		t.Fatalf("expected 1 resolution, got %d", count)
	}
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || resolved.To != "fn_target" {
		t.Fatalf("exact target = %v, want fn_target", resolved)
	}
	if resolved.Meta[basetypes.MetaResolverReason] != "import_alias" {
		t.Fatalf("resolved edge reason = %v", resolved.Meta)
	}
}

// TestClearResolvedParserMeta_PreservesWeakReason verifies that low-confidence resolution reasons are not cleared.
func TestClearResolvedParserMeta_PreservesWeakReason(t *testing.T) {
	edge := &basetypes.Edge{
		Origin: basetypes.OriginTextMatched,
		Meta: map[string]any{
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
		},
	}
	clearResolvedParserMeta(edge)
	if edge.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonCrossFileOrDynamic {
		t.Fatalf("weak resolver reason was removed: %v", edge.Meta)
	}
}

// TestResolveAll_ClearsParserMetaFromAlreadyResolvedEdge verifies that final convergence overwrites edges resolved by other phases.
func TestResolveAll_ClearsParserMetaFromAlreadyResolvedEdge(t *testing.T) {
	store := newTestStore()
	edge := &basetypes.Edge{
		From:   "fn_caller",
		To:     "fn_target",
		Kind:   basetypes.EdgeCalls,
		Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
		},
	}
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "main.go", "pkg"),
			makeNode("fn_target", basetypes.KindFunction, "Run", "run.go", "pkg"),
		},
		[]*basetypes.Edge{edge},
	)
	if count := mustResolveAll(t, New(store)); count != 0 {
		t.Fatalf("expected no rewrites, got %d", count)
	}
	resolved := findEdge(store, "fn_caller", "fn_target", basetypes.EdgeCalls)
	if _, ok := resolved.Meta[basetypes.MetaResolverReason]; ok {
		t.Fatalf("already resolved edge retained resolver reason: %v", resolved.Meta)
	}
}

// TestResolveByName_AmbiguousFallbackRecordsCandidates verifies that ambiguous fallback records candidate metadata.
func TestResolveByName_AmbiguousFallbackRecordsCandidates(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "main.go", ""),
			makeNode("fn_a", basetypes.KindFunction, "Run", "pkg_a/run.go", "pkg_a"),
			makeNode("fn_b", basetypes.KindFunction, "Run", "pkg_b/run.go", "pkg_b"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", IsResolved: false}.ToNodeID(), basetypes.EdgeCalls),
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected 1 resolution, got %d", count)
	}
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("fallback must remain unresolved")
	}
	if resolved.Meta[basetypes.MetaCandidateCount] != 2 {
		t.Fatalf("candidate count = %v, want 2", resolved.Meta[basetypes.MetaCandidateCount])
	}
	ids, ok := resolved.Meta[basetypes.MetaCandidateIDs].([]string)
	if !ok {
		t.Fatalf("candidate ids type = %T, want []string", resolved.Meta[basetypes.MetaCandidateIDs])
	}
	if len(ids) != 2 || ids[0] != "fn_a" || ids[1] != "fn_b" {
		t.Fatalf("candidate ids = %v, want [fn_a fn_b]", ids)
	}
	if resolved.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonAmbiguousFallback {
		t.Fatalf("resolver reason = %v", resolved.Meta[basetypes.MetaResolverReason])
	}
}
func TestResolveByName_ImportReachable(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "pkg_a/handler.go", "pkg_a"),
			makeNode("fn_b", basetypes.KindFunction, "Helper", "pkg_b/helper.go", "pkg_b"),
			makeNode("fn_c", basetypes.KindFunction, "Helper", "pkg_c/helper.go", "pkg_c"),
			makeNode("file_b", basetypes.KindFile, "pkg_b", "pkg_b/helper.go", "pkg_b"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Helper", IsResolved: false}.ToNodeID(), basetypes.EdgeCalls),
			{From: "fn_caller", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "pkg_b", IsResolved: false}.ToNodeID(), Kind: basetypes.EdgeImports, SourceFile: "pkg_a/handler.go"},
		},
	)
	importlink.ResolveFileImports(context.Background(), store)
	r := New(store)
	mustResolveAll(t, r)
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("reachable-path match must remain unresolved")
	}
	if resolved.Meta[basetypes.MetaCandidateEvidence] == nil {
		t.Fatal("reachable candidate evidence missing")
	}
}
func TestResolveAll_BatchReindex(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Main", "main.go", "main"),
			makeNode("fn_target", basetypes.KindFunction, "Run", "run.go", "main"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", unresolvedTestID("Run"), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected 1 resolution, got %d", count)
	}
	if edge := findCallEdge(store, "fn_caller"); edge == nil || basetypes.IsResolvedTarget(edge.To) {
		t.Fatal("unresolved candidate evidence not persisted")
	}
}
func TestResolveImport_DirectoryMatch(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "svc/handler.go", "svc"),
			makeNode("file_target", basetypes.KindFile, "gin", "vendor/github.com/gin-gonic/gin/gin.go", "vendor"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/github.com/gin-gonic/gin", IsResolved: false}.ToNodeID(), basetypes.EdgeImports),
		},
	)
	importlink.ResolveFileImports(context.Background(), store)
	if findEdge(store, "fn_caller", "file_target", basetypes.EdgeImports) == nil {
		t.Fatal("import should resolve to directory-matched file node")
	}
}
func TestLayeredConfidence(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "pkg/x.go", "pkg"),
			makeNode("fn_same", basetypes.KindFunction, "Do", "pkg/do.go", "pkg"),
			makeNode("fn_other", basetypes.KindFunction, "Do", "other/do.go", "other"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Do", IsResolved: false}.ToNodeID(), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	mustResolveAll(t, r)
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || resolved.To != "fn_same" {
		t.Fatalf("same-package target = %v, want fn_same", resolved)
	}
}
func TestResolveContext_IndexBuilt(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("n1", basetypes.KindFunction, "Alpha", "a.go", "repo"),
			makeNode("n2", basetypes.KindFunction, "Alpha", "b.go", "repo"),
			makeNode("n3", basetypes.KindFile, "f.go", "f.go", "repo"),
		},
		[]*basetypes.Edge{
			makeEdge("n1", unresolvedTestID("Beta"), basetypes.EdgeCalls),
		},
	)
	ctx := mustBuildResolverContext(t, context.Background(), store)
	if len(ctx.nodesByName["Alpha"]) != 2 {
		t.Errorf("expected 2 Alpha nodes, got %d", len(ctx.nodesByName["Alpha"]))
	}
	if len(ctx.dirIndex) == 0 {
		t.Error("dirIndex should not be empty")
	}
	if len(ctx.nodeByID) != 3 {
		t.Errorf("expected 3 nodes in nodeByID, got %d", len(ctx.nodeByID))
	}
}
func TestResolveByName_NoCandidate(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Main", "main.go", "main"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", unresolvedTestID("NonExistent"), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 0 {
		t.Fatalf("expected 0 resolutions for non-existent target, got %d", count)
	}
}
func TestResolveAll_MultipleEdges(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_a", basetypes.KindFunction, "A", "a.go", "pkg"),
			makeNode("fn_b", basetypes.KindFunction, "B", "a.go", "pkg"),
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "a.go", "pkg"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", unresolvedTestID("A"), basetypes.EdgeCalls),
			makeEdge("fn_caller", unresolvedTestID("B"), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 2 {
		t.Fatalf("expected 2 resolutions, got %d", count)
	}
	if edge := findCallEdge(store, "fn_caller"); edge == nil || basetypes.IsResolvedTarget(edge.To) {
		t.Fatal("first call must remain unresolved")
	}
}
func TestResolveByName_GlobalFallback(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "dir_a/orphan.go", ""),
			makeNode("fn_target", basetypes.KindFunction, "DoThing", "dir_b/x.go", "other"),
		},
		[]*basetypes.Edge{
			makeEdge("fn_caller", unresolvedTestID("DoThing"), basetypes.EdgeCalls),
		},
	)
	r := New(store)
	mustResolveAll(t, r)
	resolved := findCallEdge(store, "fn_caller")
	if resolved == nil || basetypes.IsResolvedTarget(resolved.To) {
		t.Fatal("global fallback must remain unresolved")
	}
	if resolved.Origin != basetypes.OriginTextMatched {
		t.Errorf("global fallback should retain text-matched origin, got %q", resolved.Origin)
	}
}
func TestResolveImport_CanonicalImportToNode(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "svc/handler.go", "svc"),
			makeNode("file_target", basetypes.KindFile, "gin", "vendor/github.com/gin-gonic/gin/gin.go", "vendor"),
		},
		[]*basetypes.Edge{
			{From: "fn_caller", To: basetypes.ToNode{NodeKind: basetypes.KindImport, Name: "vendor/github.com/gin-gonic/gin", PkgName: "vendor/github.com/gin-gonic/gin"}.ToNodeID(), Kind: basetypes.EdgeImports},
		},
	)
	importlink.ResolveFileImports(context.Background(), store)
	resolved := findEdge(store, "fn_caller", "file_target", basetypes.EdgeImports)
	if resolved == nil {
		t.Fatal("canonical import target should resolve to directory-matched file node")
	}
}
func TestResolveImport_ResolvedCanonicalImportToNode(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "svc/handler.go", "svc"),
			makeNode("file_target", basetypes.KindFile, "user", "svc/user/user.go", "svc"),
		},
		[]*basetypes.Edge{
			{
				From: "fn_caller",
				To: basetypes.ToNode{
					NodeKind:   basetypes.KindImport,
					PkgName:    "svc/user",
					IsResolved: true,
				}.ToNodeID(),
				Kind: basetypes.EdgeImports,
			},
		},
	)
	importlink.ResolveFileImports(context.Background(), store)
	if findEdge(store, "fn_caller", "file_target", basetypes.EdgeImports) == nil {
		t.Fatal("resolved canonical import ToNode should still resolve to the file node")
	}
}
func TestResolveByName_MethodOnlyTarget(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "svc/main.go", "svc"),
			makeNode("method_run", basetypes.KindMethod, "Run", "svc/worker.go", "svc"),
		},
		[]*basetypes.Edge{
			makeEdge(
				"fn_caller",
				basetypes.ToNode{NodeKind: basetypes.KindMethod, Method: "Run", IsResolved: false}.ToNodeID(),
				basetypes.EdgeCalls,
			),
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected 1 method-only resolution, got %d", count)
	}
	if edge := findCallEdge(store, "fn_caller"); edge == nil || basetypes.IsResolvedTarget(edge.To) {
		t.Fatal("method-only name match must remain unresolved")
	}
}
func TestResolveImportedCall_SourceImportResolvedTarget(t *testing.T) {
	store := newTestStore()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Caller", "svc/main.go", "svc"),
			makeNode("method_run", basetypes.KindMethod, "Run", "svc/user/user.go", "svc"),
		},
		[]*basetypes.Edge{
			{
				From: "fn_caller",
				To: basetypes.ToNode{
					NodeKind:   basetypes.KindMethod,
					Name:       "Run",
					Method:     "Run",
					PkgName:    "svc/user",
					IsResolved: true,
				}.ToNodeID(),
				Kind:               basetypes.EdgeCalls,
				ResolutionState:    basetypes.ResolutionUnresolved,
				ResolutionEvidence: basetypes.EvidenceExplicitImport,
			},
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected 1 explicit-import rewrite, got %d", count)
	}
	if findEdge(store, "fn_caller", "method_run", basetypes.EdgeCalls) == nil {
		t.Fatal("explicit-import resolved target should rewrite to workspace method")
	}
}
func TestResolveAll_PreservesStructuredStdlibReceiverCall(t *testing.T) {
	store := newTestStore()
	toNode := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "Write",
		Method:     "Write",
		PkgName:    "net/http",
		TypeName:   "ResponseWriter",
		Language:   basetypes.LanguageGo,
		IsResolved: true,
	}
	targetID := toNode.ToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "main.go", "svc"),
			makeNode("local_write", basetypes.KindMethod, "Write", "writer.go", "svc"),
		},
		[]*basetypes.Edge{
			{
				From:              "fn_caller",
				To:                targetID,
				Kind:              basetypes.EdgeCalls,
				TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
				Origin: basetypes.OriginASTResolved,
			},
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 0 {
		t.Fatalf("expected 0 rewrites, got %d", count)
	}
	if findEdge(store, "fn_caller", targetID, basetypes.EdgeCalls) == nil {
		t.Fatal("structured stdlib receiver call should be preserved")
	}
	if findEdge(store, "fn_caller", "local_write", basetypes.EdgeCalls) != nil {
		t.Fatal("stdlib receiver call must not rewrite to local same-name method")
	}
}
func TestResolveByName_FiltersCandidatesByArgCount(t *testing.T) {
	store := newTestStore()
	one := basetypes.ExactArity(1)
	two := basetypes.ExactArity(2)
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "fn_caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "pkg", Language: basetypes.LanguageGo},
			{ID: "fn_a_one", Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/one.go", PkgName: "pkg", Language: basetypes.LanguageGo, ArgCount: &one},
			{ID: "fn_b_two", Kind: basetypes.KindFunction, Name: "Run", FilePath: "pkg/two.go", PkgName: "pkg", Language: basetypes.LanguageGo, ArgCount: &two},
		},
		[]*basetypes.Edge{
			{
				From:     "fn_caller",
				To:       basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Run", ArgCount: &two, IsResolved: false}.ToNodeID(),
				Kind:     basetypes.EdgeCalls,
				ArgCount: &two,
			},
		},
	)
	r := New(store)
	count := mustResolveAll(t, r)
	if count != 1 {
		t.Fatalf("expected 1 resolution, got %d", count)
	}
	if edge := findCallEdge(store, "fn_caller"); edge == nil || basetypes.IsResolvedTarget(edge.To) {
		t.Fatal("arity-filtered candidate must remain unresolved")
	}
}
func TestResolveByName_FiltersZeroArgCalls(t *testing.T) {
	store := newTestStore()
	zero := basetypes.ExactArity(0)
	one := basetypes.ExactArity(1)
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			{ID: "fn_caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "pkg/main.go", PkgName: "pkg", Language: basetypes.LanguageGo},
			{ID: "fn_a_one", Kind: basetypes.KindFunction, Name: "Open", FilePath: "pkg/one.go", PkgName: "pkg", Language: basetypes.LanguageGo, ArgCount: &one},
			{ID: "fn_b_zero", Kind: basetypes.KindFunction, Name: "Open", FilePath: "pkg/zero.go", PkgName: "pkg", Language: basetypes.LanguageGo, ArgCount: &zero},
		},
		[]*basetypes.Edge{
			{
				From:     "fn_caller",
				To:       basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Open", ArgCount: &zero, IsResolved: false}.ToNodeID(),
				Kind:     basetypes.EdgeCalls,
				ArgCount: &zero,
			},
		},
	)
	r := New(store)
	mustResolveAll(t, r)
	if edge := findCallEdge(store, "fn_caller"); edge == nil || basetypes.IsResolvedTarget(edge.To) {
		t.Fatal("zero-arg candidate must remain unresolved")
	}
}
func TestResolveFrom_ValueFlowConstructorType(t *testing.T) {
	store := newTestStore()
	from := basetypes.ToNode{
		NodeKind:   basetypes.KindType,
		Name:       "InterfaceImpl",
		Language:   basetypes.LanguageJava,
		IsResolved: false,
	}.ToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("type_impl", basetypes.KindType, "InterfaceImpl", "cmd_exec/InterfaceImpl.java", "testdata.java.cmd_exec"),
			makeNode("local_runner", basetypes.KindLocal, "runner", "cmd_exec/FuncCall.java", "testdata.java.cmd_exec"),
		},
		[]*basetypes.Edge{
			{From: from, To: "local_runner", Kind: basetypes.EdgeValueFlow, SourceFile: "cmd_exec/FuncCall.java", Line: 12},
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected 1 from-side resolution, got %d", count)
	}
	if findEdge(store, "type_impl", "local_runner", basetypes.EdgeValueFlow) == nil {
		t.Fatal("constructor value_flow source should resolve to the type node")
	}
	if findEdge(store, from, "local_runner", basetypes.EdgeValueFlow) != nil {
		t.Fatal("old unresolved value_flow source should be removed")
	}
}
func TestResolveFrom_ReturnsToFollowsCallsite(t *testing.T) {
	store := newTestStore()
	from := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "CombinedOutput",
		Method:     "CombinedOutput",
		Language:   basetypes.LanguageGo,
		IsResolved: false,
	}.ToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Run", "main.go", "pkg"),
			makeNode("method_combined_output", basetypes.KindMethod, "CombinedOutput", "exec.go", "pkg"),
			makeNode("local_out", basetypes.KindLocal, "out", "main.go", "pkg"),
		},
		[]*basetypes.Edge{
			{From: "fn_caller", To: "method_combined_output", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 21, Origin: basetypes.OriginASTResolved},
			{From: from, To: "local_out", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 21},
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected 1 returns_to source resolution, got %d", count)
	}
	if findEdge(store, "method_combined_output", "local_out", basetypes.EdgeReturnsTo) == nil {
		t.Fatal("returns_to source should follow the resolved call target")
	}
	if findEdge(store, from, "local_out", basetypes.EdgeReturnsTo) != nil {
		t.Fatal("old unresolved returns_to source should be removed")
	}
}
func TestResolveFrom_ArgOfFollowsCallsite(t *testing.T) {
	store := newTestStore()
	from := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "RunByInterface",
		Language:   basetypes.LanguageGo,
		IsResolved: false,
	}.ToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("fn_caller", basetypes.KindFunction, "Handler", "main.go", "pkg"),
			makeNode("fn_run_by_interface", basetypes.KindFunction, "RunByInterface", "func_call.go", "pkg"),
			makeNode("method_write", basetypes.KindMethod, "Write", "http.go", "pkg"),
		},
		[]*basetypes.Edge{
			{From: "fn_caller", To: "fn_run_by_interface", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 16, Origin: basetypes.OriginASTResolved},
			{From: from, To: "method_write", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 16},
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected 1 arg_of source resolution, got %d", count)
	}
	if findEdge(store, "fn_run_by_interface", "method_write", basetypes.EdgeArgOf) == nil {
		t.Fatal("arg_of source should follow the resolved function call")
	}
	if findEdge(store, from, "method_write", basetypes.EdgeArgOf) != nil {
		t.Fatal("old unresolved arg_of source should be removed")
	}
}
func TestResolveFrom_ArgOfMemberExpressionBase(t *testing.T) {
	store := newTestStore()
	from := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "cmd.c_str",
		Language:   basetypes.LanguageCpp,
		IsResolved: false,
	}.ToNodeID()
	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{
			makeNode("method_exec", basetypes.KindMethod, "exec", "common/VulnParent.cpp", "common"),
			makeNode("param_cmd", basetypes.KindParam, "cmd", "common/VulnParent.cpp", "common"),
			makeNode("builtin_system", basetypes.KindFunction, "system", "", ""),
		},
		[]*basetypes.Edge{
			{From: "param_cmd", To: "method_exec", Kind: basetypes.EdgeParamOf, SourceFile: "common/VulnParent.cpp", Line: 5},
			{From: from, To: "builtin_system", Kind: basetypes.EdgeArgOf, SourceFile: "common/VulnParent.cpp", Line: 6},
		},
	)
	count := mustResolveAll(t, New(store))
	if count != 1 {
		t.Fatalf("expected 1 member expression source resolution, got %d", count)
	}
	if findEdge(store, "param_cmd", "builtin_system", basetypes.EdgeArgOf) == nil {
		t.Fatal("member expression arg_of source should resolve to the base variable")
	}
	if findEdge(store, from, "builtin_system", basetypes.EdgeArgOf) != nil {
		t.Fatal("old unresolved member expression source should be removed")
	}
}
