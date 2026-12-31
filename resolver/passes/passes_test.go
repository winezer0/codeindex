package passes

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func makeTestNode(id string, kind basetypes.NodeKind, name, filePath string) *basetypes.Node {
	return &basetypes.Node{
		ID: id, Kind: kind, Name: name, FilePath: filePath, Language: "go",
	}
}
func makeTestEdge(from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	return &basetypes.Edge{From: from, To: to, Kind: kind, SourceFile: from + ".go"}
}
func newPassStore() *graph_memory.Graph {
	return graph_memory.New()
}
func mustBindBareNameScopeRefs(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := BindBareNameScopeRefs(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustSynthesizeExternalCalls(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := SynthesizeExternalCalls(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustResolveBuiltins(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := ResolveBuiltins(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustNormalizeExternalCallProvenance(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := NormalizeExternalCallProvenance(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustInferImplements(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := InferImplements(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustResolveSpeculativeDispatch(t *testing.T, ctx context.Context, g graph_store.Store) int {
	t.Helper()
	count, err := ResolveSpeculativeDispatch(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	return count
}
func mustBuildImportClosure(t *testing.T, g graph_store.Store) map[string]map[string]struct{} {
	t.Helper()
	got, err := buildImportClosure(context.Background(), g)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
func makeUnresolvedBareName(name string) string {
	return basetypes.ToNode{Name: name}.InitToNodeID()
}
func makeUnresolvedNamed(kind basetypes.NodeKind, name string) string {
	return basetypes.ToNode{NodeKind: kind, Name: name}.InitToNodeID()
}
func makeResolvedBinding(kind basetypes.NodeKind, name, file string, line int) string {
	return basetypes.ToNode{NodeKind: kind, Name: name, FilePath: file, StartLine: line, IsResolved: true}.InitToNodeID()
}
func TestBindBareName_Basic(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNodeContext(context.Background(), makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	paramID := makeResolvedBinding(basetypes.KindParam, "req", "pkg/foo.go", 1)
	g.AddNodeContext(context.Background(), makeTestNode(paramID, basetypes.KindParam, "req", "pkg/foo.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})
	callerID := makeResolvedBinding(basetypes.KindLocal, "call", "pkg/foo.go", 5)
	g.AddNodeContext(context.Background(), makeTestNode(callerID, basetypes.KindLocal, "call", "pkg/foo.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: callerID, To: owner, Kind: basetypes.EdgeMemberOf})
	edge := &basetypes.Edge{From: callerID, To: makeUnresolvedBareName("req"), Kind: basetypes.EdgeReads}
	g.AddEdgeContext(context.Background(), edge)
	count := mustBindBareNameScopeRefs(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 rewrite, got %d", count)
	}
	if edge.To != paramID {
		t.Fatalf("expected edge rewritten to param %s, got %s", paramID, edge.To)
	}
}
func TestBindBareName_ParamFallback(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNodeContext(context.Background(), makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	paramID := makeResolvedBinding(basetypes.KindParam, "req", "pkg/foo.go", 1)
	g.AddNodeContext(context.Background(), makeTestNode(paramID, basetypes.KindParam, "req", "pkg/foo.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})
	localID := makeResolvedBinding(basetypes.KindLocal, "call", "pkg/foo.go", 5)
	g.AddNodeContext(context.Background(), makeTestNode(localID, basetypes.KindLocal, "call", "pkg/foo.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: localID, To: owner, Kind: basetypes.EdgeMemberOf})
	edge := &basetypes.Edge{From: localID, To: makeUnresolvedBareName("req"), Kind: basetypes.EdgeReads}
	g.AddEdgeContext(context.Background(), edge)
	count := mustBindBareNameScopeRefs(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 rewrite, got %d", count)
	}
	if edge.To != paramID {
		t.Fatalf("expected fallback to param %s, got %s", paramID, edge.To)
	}
}
func TestBindBareName_NoMatch(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNodeContext(context.Background(), makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	unresolved := makeUnresolvedBareName("nonexistent")
	edge := &basetypes.Edge{From: owner, To: unresolved, Kind: basetypes.EdgeReads}
	g.AddEdgeContext(context.Background(), edge)
	count := mustBindBareNameScopeRefs(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 rewrites, got %d", count)
	}
	if edge.To != unresolved {
		t.Fatal("edge should not be rewritten when no match")
	}
}
func TestBindBareName_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := mustBindBareNameScopeRefs(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}
func TestSynthesizeExternalCalls_SkipNonExternal(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	edge := &basetypes.Edge{
		From: "fn", To: "pkg/local::Helper",
		Kind: basetypes.EdgeCalls, SourceFile: "main.go",
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustSynthesizeExternalCalls(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 synthesized, got %d", count)
	}
}
func TestResolveBuiltins_RewritesCanonicalUnresolvedBareName(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	edge := &basetypes.Edge{From: "fn", To: makeUnresolvedBareName("make"), Kind: basetypes.EdgeCalls}
	g.AddEdgeContext(context.Background(), edge)
	count := mustResolveBuiltins(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 builtin rewrite, got %d", count)
	}
	node, err := graph_store.ReadNodeStrict(t.Context(), g, edge.To)
	if err != nil || node == nil {
		t.Fatalf("read resolved builtin: %v", err)
	}
	parsed := node.IdentityTarget()
	if !parsed.IsResolved {
		t.Fatal("expected builtin target to be resolved")
	}
	if parsed.Name != "make" {
		t.Fatalf("expected builtin name make, got %q", parsed.Name)
	}
	if parsed.Language != basetypes.LanguageGo {
		t.Fatalf("expected builtin language go, got %q", parsed.Language)
	}
}
func TestResolveBuiltins_RewritesTypedFunctionTarget(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	edge := &basetypes.Edge{From: "fn", To: makeUnresolvedNamed(basetypes.KindFunction, "make"), Kind: basetypes.EdgeCalls}
	g.AddEdgeContext(context.Background(), edge)
	count := mustResolveBuiltins(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 builtin rewrite, got %d", count)
	}
	node, err := graph_store.ReadNodeStrict(t.Context(), g, edge.To)
	if err != nil || node == nil {
		t.Fatalf("read resolved builtin: %v", err)
	}
	parsed := node.IdentityTarget()
	if !parsed.IsResolved || parsed.NodeKind != basetypes.KindFunction || parsed.Name != "make" {
		t.Fatalf("expected resolved builtin make, got %+v", parsed)
	}
}
func TestSynthesizeExternalCalls_UsesEdgeSource(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	toID := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Println",
		PkgName:    "fmt",
		Language:   "go",
		IsResolved: false,
	}.InitToNodeID()
	edge := &basetypes.Edge{
		From:              "fn",
		To:                toID,
		Kind:              basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleStandardLibrary,
		ResolutionState:   basetypes.ResolutionExternal,
		SourceFile:        "main.go",
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustSynthesizeExternalCalls(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected filtered call to avoid synthesis, got %d", count)
	}
	if got := graph_testutil.OutEdges(t, context.Background(), g, "fn"); len(got) != 0 {
		t.Fatalf("expected filtered call edge to be removed, got %d edges", len(got))
	}
}
func TestSynthesizeExternalCallsWithFilterRemovesRelatedDataflow(t *testing.T) {
	ctx := context.Background()
	g := newPassStore()
	if err := g.AddNodeContext(ctx, makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go")); err != nil {
		t.Fatal(err)
	}
	target := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Println", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	call := &basetypes.Edge{From: "fn", To: target, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, SourceFile: "main.go", Line: 10}
	arg := &basetypes.Edge{From: "arg", To: target, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10}
	returns := &basetypes.Edge{From: target, To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 10, Meta: map[string]any{basetypes.MetaReturnsToCall: true}}
	ambiguousArg := &basetypes.Edge{From: "other-arg", To: "other-target", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10}
	other := &basetypes.Edge{From: "fn", To: "other", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 11}
	for _, edge := range []*basetypes.Edge{call, arg, returns, ambiguousArg, other} {
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	count, stats, err := SynthesizeExternalCallsWithFilter(ctx, g, filter)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || stats.FilteredCallsTotal != 1 || stats.FilteredRelatedEdgesTotal != 2 || stats.CleanupSkipped != 1 {
		t.Fatalf("count = %d, stats = %#v", count, stats)
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 2 {
		t.Fatalf("remaining edges = %#v", edges)
	}
}

func TestSynthesizeExternalCallsWithFilterRemovesUnresolvedRelatedArgument(t *testing.T) {
	ctx := context.Background()
	g := newPassStore()
	if err := g.AddNodeContext(ctx, makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go")); err != nil {
		t.Fatal(err)
	}
	resolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Println", PkgName: "fmt", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Println", PkgName: "unsafe", Language: basetypes.LanguageGo}.InitToNodeID()
	call := &basetypes.Edge{From: "fn", To: resolved, Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, SourceFile: "main.go", Line: 10, SourceCol: 4}
	arg := &basetypes.Edge{From: "arg", To: unresolved, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 4, Meta: map[string]any{basetypes.MetaCalleeTarget: unresolved}}
	for _, edge := range []*basetypes.Edge{call, arg} {
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		t.Fatal(err)
	}
	_, stats, err := SynthesizeExternalCallsWithFilter(ctx, g, filter)
	if err != nil {
		t.Fatal(err)
	}
	if stats.FilteredCallsTotal != 1 || stats.FilteredRelatedEdgesTotal != 1 || stats.CleanupSkipped != 0 {
		t.Fatalf("stats = %#v", stats)
	}
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != 0 {
		t.Fatalf("remaining edges = %#v", edges)
	}
}

func TestSameCallTargetNameIgnoresPlaceholderPackage(t *testing.T) {
	arg := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "unsafe", Language: basetypes.LanguageGo}
	call := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true}
	if !sameCallTargetName(arg, call) {
		t.Fatal("same-callsite placeholder package must not override the resolved call target")
	}
}
func TestResolveBuiltinsWithFilterRemovesConfiguredBuiltin(t *testing.T) {
	ctx := context.Background()
	g := newPassStore()
	if err := g.AddNodeContext(ctx, makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go")); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{From: "fn", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 3}
	edge.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "make", Language: basetypes.LanguageGo})
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	filter := callfilter.NewFilter(map[string]map[basetypes.SystemLayer]map[string]map[string]callfilter.Match{
		basetypes.LanguageGo: {basetypes.SystemLayerBuiltin: {"": {"make": {RuleID: "go-test-builtin", Reason: "test"}}}},
	})
	count, stats, err := ResolveBuiltinsWithFilter(ctx, g, filter)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || stats.FilteredCallsTotal != 1 {
		t.Fatalf("count = %d, stats = %#v", count, stats)
	}
	if edges := graph_testutil.OutEdges(t, ctx, g, "fn"); len(edges) != 0 {
		t.Fatalf("filtered builtin edges = %#v", edges)
	}
}
func TestSynthesizeExternalCalls_InfersStdlibSourceFromResolvedToNode(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	toID := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Command",
		Method:     "Command",
		PkgName:    "os/exec",
		Language:   basetypes.LanguageGo,
		IsResolved: true,
	}.InitToNodeID()
	edge := &basetypes.Edge{
		From:       "fn",
		To:         toID,
		Kind:       basetypes.EdgeCalls,
		SourceFile: "main.go",
		Origin:     basetypes.OriginASTResolved,
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustSynthesizeExternalCalls(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 synthesized edge, got %d", count)
	}
	if edge.TargetModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("expected inferred standard-library class, got %v", edge.TargetModuleClass)
	}
	if edge.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin to be preserved, got %s", edge.Origin)
	}
	node := graph_testutil.Node(t, context.Background(), g, edge.To)
	if node == nil {
		t.Fatal("expected synthesized stdlib node")
	}
	if node.ModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("expected node standard-library class, got %v", node.ModuleClass)
	}
	if node.PkgName != "os/exec" || node.Name != "Command" {
		t.Fatalf("unexpected synthesized node: pkg=%q name=%q", node.PkgName, node.Name)
	}
}
func TestSynthesizeExternalCalls_MaterializesUnresolvedStdlibImportTarget(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	target := basetypes.ToNode{
		NodeKind:  basetypes.KindFunction,
		Name:      "Command",
		FilePath:  "main.go",
		StartLine: 10,
		PkgName:   "os/exec",
		Language:  basetypes.LanguageGo,
	}
	edge := &basetypes.Edge{
		From: "fn", To: target.InitToNodeID(), Kind: basetypes.EdgeCalls,
		ResolutionState: basetypes.ResolutionUnresolved, ResolutionEvidence: basetypes.EvidenceExplicitImport, SourceFile: "main.go",
	}
	g.AddEdgeContext(context.Background(), edge)
	if got := mustSynthesizeExternalCalls(t, context.Background(), g); got != 1 {
		t.Fatalf("expected one synthesized edge, got %d", got)
	}
	node, err := graph_store.ReadNodeStrict(t.Context(), g, edge.To)
	if err != nil || node == nil {
		t.Fatalf("read resolved builtin: %v", err)
	}
	parsed := node.IdentityTarget()
	if !parsed.IsResolved || parsed.PkgName != "os/exec" || parsed.Name != "Command" {
		t.Fatalf("unexpected materialized target: %#v", parsed)
	}
	if edge.TargetModuleClass != basetypes.ModuleStandardLibrary || edge.Origin != basetypes.OriginASTInferred {
		t.Fatalf("unexpected materialized provenance: module=%v origin=%s", edge.TargetModuleClass, edge.Origin)
	}
}
func TestSynthesizeExternalCalls_MaterializesCppSystem(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.cpp"))
	target := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "system", PkgName: "cstdlib",
		Language: basetypes.LanguageCpp,
	}
	edge := &basetypes.Edge{From: "fn", To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, TargetModuleClass: basetypes.ModuleStandardLibrary, SourceFile: "main.cpp", Line: 6}
	g.AddEdgeContext(context.Background(), edge)
	if got := mustSynthesizeExternalCalls(t, context.Background(), g); got != 1 {
		t.Fatalf("expected one synthesized C++ edge, got %d", got)
	}
	node, err := graph_store.ReadNodeStrict(t.Context(), g, edge.To)
	if err != nil || node == nil {
		t.Fatalf("read resolved builtin: %v", err)
	}
	parsed := node.IdentityTarget()
	if !parsed.IsResolved || parsed.Name != "system" || parsed.PkgName != "cstdlib" {
		t.Fatalf("unexpected C++ target: %#v", parsed)
	}
	if node.ModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("unexpected C++ external node: %#v", node)
	}
}

// TestSynthesizeExternalCalls_ClassifiesStructuredTargetAsInferred verifies that
// an external import target without a local provider is not treated as text-only.
func TestSynthesizeExternalCalls_ClassifiesStructuredTargetAsInferred(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	target := basetypes.ToNode{
		NodeKind:   basetypes.KindFunction,
		Name:       "Command",
		PkgName:    "os/exec",
		Language:   basetypes.LanguageGo,
		IsResolved: true,
	}
	edge := &basetypes.Edge{
		From: "fn", To: target.InitToNodeID(), Kind: basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleStandardLibrary, SourceFile: "main.go",
	}
	g.AddEdgeContext(context.Background(), edge)
	if got := mustSynthesizeExternalCalls(t, context.Background(), g); got != 1 {
		t.Fatalf("expected one redirect to add the qualified identity, got %d", got)
	}
	if parsed := graph_testutil.Node(t, context.Background(), g, edge.To); parsed == nil || parsed.QualName != "os/exec.Command" {
		t.Fatalf("qualified target = %+v", parsed)
	}
	if edge.Origin != basetypes.OriginASTInferred {
		t.Fatalf("expected ast_inferred origin, got %s", edge.Origin)
	}
}

// TestNormalizeExternalCallProvenance upgrades an already materialized stdlib call.
func TestNormalizeExternalCallProvenance(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	edge := &basetypes.Edge{
		From: "fn",
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query", PkgName: "database/sql", TypeName: "DB", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, Origin: basetypes.OriginTextMatched,
	}
	g.AddEdgeContext(context.Background(), edge)
	if got := mustNormalizeExternalCallProvenance(t, context.Background(), g); got != 1 {
		t.Fatalf("expected one upgrade, got %d", got)
	}
	if edge.Origin != basetypes.OriginASTInferred || edge.TargetModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("unexpected provenance: module=%v origin=%s", edge.TargetModuleClass, edge.Origin)
	}
}

// TestNormalizeExternalCallProvenanceFallsBackToUniqueSameLineCall verifies semantic calls without columns still align arguments.
func TestNormalizeExternalCallProvenanceFallsBackToUniqueSameLineCall(t *testing.T) {
	ctx := context.Background()
	g := newPassStore()
	target := &basetypes.Node{
		ID:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID(),
		Kind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo,
		ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
	}
	target.InitNodeID()
	if err := g.AddNodeContext(ctx, target); err != nil {
		t.Fatal(err)
	}
	unresolved := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "unsafe", Language: basetypes.LanguageGo}
	call := &basetypes.Edge{From: "fn", To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10, ResolutionState: basetypes.ResolutionExternal, TargetModuleClass: basetypes.ModuleStandardLibrary, Origin: basetypes.OriginLSPResolved}
	arg := &basetypes.Edge{From: "arg", Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10, SourceCol: 12}
	arg.SetTarget(unresolved)
	for _, edge := range []*basetypes.Edge{call, arg} {
		if err := g.AddEdgeContext(ctx, edge); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustNormalizeExternalCallProvenance(t, ctx, g); got != 1 {
		t.Fatalf("normalized edges = %d, want 1", got)
	}
	if arg.To != target.ID || arg.ResolutionState != basetypes.ResolutionExternal || arg.Origin != basetypes.OriginLSPResolved {
		t.Fatalf("normalized argument = %#v", arg)
	}
}

// TestUniqueExternalCallTargetRejectsSameLineAmbiguity verifies fallback never guesses between distinct targets.
func TestUniqueExternalCallTargetRejectsSameLineAmbiguity(t *testing.T) {
	argTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", Language: basetypes.LanguageGo}.InitToNodeID()
	edge := &basetypes.Edge{To: argTarget, SourceFile: "main.go", Line: 10, SourceCol: 12}
	calls := []*basetypes.Edge{
		{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "a", IsResolved: true}.InitToNodeID(), ResolutionState: basetypes.ResolutionExternal},
		{To: basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "b", IsResolved: true}.InitToNodeID(), ResolutionState: basetypes.ResolutionExternal},
	}
	if got := uniqueExternalCallTarget(edge, nil, calls, nil); got != nil {
		t.Fatalf("ambiguous fallback selected %s", got.To)
	}
}

func TestSynthesizeExternalCalls_UsesExactPackageCallableFallback(t *testing.T) {
	for _, test := range []struct {
		name, packagePath string
		enabled           bool
		want              int
	}{
		{name: "exact package", packagePath: "net/http", enabled: true, want: 1},
		{name: "disabled", packagePath: "net/http", enabled: false, want: 0},
		{name: "similar package", packagePath: "net/http2", enabled: true, want: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			g := newPassStore()
			g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
			target := basetypes.ToNode{
				NodeKind: basetypes.KindFunction, Name: "FutureHandler", PkgName: test.packagePath,
				Language: basetypes.LanguageGo, IsResolved: false,
			}
			edge := &basetypes.Edge{
				From: "fn", To: target.InitToNodeID(), Kind: basetypes.EdgeCalls, SourceFile: "main.go",
				TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
				ResolutionEvidence: basetypes.EvidenceExplicitImport,
			}
			g.AddEdgeContext(context.Background(), edge)
			got, _, err := SynthesizeExternalCallsWithFilterOptions(context.Background(), g, nil, ExternalCallOptions{EnableStdlibCallableFallback: test.enabled})
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("synthesized calls = %d, want %d", got, test.want)
			}
			if test.want == 1 {
				if graph_testutil.Node(t, context.Background(), g, edge.To) == nil || edge.ResolutionEvidence&basetypes.EvidenceHeuristic == 0 || edge.Meta[basetypes.MetaCallableFallback] != true {
					t.Fatalf("fallback edge lacks resolved low-confidence provenance: %#v", edge)
				}
			}
		})
	}
}

func TestSynthesizeExternalCalls_PreservesScopeAwareToNodeFields(t *testing.T) {
	g := newPassStore()
	scopeID, err := scope.BuildScopeID("workspace-a", "repo-a", ".")
	if err != nil {
		t.Fatal(err)
	}
	caller := makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go")
	caller.RepoPrefix = "repo-a"
	caller.WorkspaceID = "workspace-a"
	caller.ProjectID = "."
	caller.ScopeID = scopeID
	caller.InitNodeID()
	if err := g.AddNodeContext(context.Background(), caller); err != nil {
		t.Fatal(err)
	}
	toID := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "Do",
		Method:     "Do",
		PkgName:    "github.com/acme/sdk",
		Language:   "go",
		Version:    "v1.2.3",
		ImportType: basetypes.ImportTypePackage,
		RepoPrefix: "repo-a",
		ScopeID:    scopeID,
		IsResolved: false,
	}.InitToNodeID()
	edge := &basetypes.Edge{
		From:              caller.ID,
		To:                toID,
		Kind:              basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleDependency,
		ResolutionState:   basetypes.ResolutionExternal,
		SourceFile:        "main.go",
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustSynthesizeExternalCalls(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 synthesized edge, got %d", count)
	}
	node := graph_testutil.Node(t, context.Background(), g, edge.To)
	if node == nil || !node.HasNativeIdentity() {
		t.Fatalf("expected persisted native target %s", edge.To)
	}
	parsed := node.IdentityTarget()
	if parsed.NodeKind != basetypes.KindMethod {
		t.Fatalf("expected method kind, got %s", parsed.NodeKind)
	}
	if parsed.Name != "Do" {
		t.Fatalf("expected name Do, got %q", parsed.Name)
	}
	if parsed.PkgName != "github.com/acme/sdk" {
		t.Fatalf("expected pkg github.com/acme/sdk, got %q", parsed.PkgName)
	}
	if parsed.Ecosys != "" {
		t.Fatalf("expected empty ecosys, got %q", parsed.Ecosys)
	}
	if parsed.Language != "go" {
		t.Fatalf("expected language go, got %q", parsed.Language)
	}
	if parsed.Version != "" {
		t.Fatalf("expected version extension to be removed, got %q", parsed.Version)
	}
	if parsed.ImportType != "" {
		t.Fatalf("expected import type extension to be removed, got %q", parsed.ImportType)
	}
	if parsed.ScopeID != scopeID {
		t.Fatalf("expected scope %s, got %q", scopeID, parsed.ScopeID)
	}
	if node.Kind != basetypes.KindMethod {
		t.Fatalf("expected node kind method, got %s", node.Kind)
	}
	if node.Meta[basetypes.MetaSynthetic] != true {
		t.Fatal("expected synthetic node meta")
	}
	if node.ModuleClass != basetypes.ModuleDependency {
		t.Fatalf("expected dependency module class, got %v", node.ModuleClass)
	}
}
func TestSynthesizeExternalCalls_PreservesStructuredStdlibReceiverCall(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Handler", "main.go"))
	toID := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "Write",
		Method:     "Write",
		PkgName:    "net/http",
		TypeName:   "ResponseWriter",
		Language:   basetypes.LanguageGo,
		IsResolved: true,
	}.InitToNodeID()
	edge := &basetypes.Edge{
		From:              "fn",
		To:                toID,
		Kind:              basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleStandardLibrary,
		ResolutionState:   basetypes.ResolutionExternal,
		SourceFile:        "main.go",
		Origin:            basetypes.OriginASTResolved,
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustSynthesizeExternalCalls(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 synthesized edges, got %d", count)
	}
	canonicalToID := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "net/http",
		QualName: "net/http.ResponseWriter.Write", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true,
	}.NativeNodeID()
	if edge.To != canonicalToID {
		t.Fatalf("structured stdlib receiver target = %s, want %s", edge.To, canonicalToID)
	}
	if edge.Origin != basetypes.OriginASTResolved {
		t.Fatalf("expected ast_resolved origin, got %s", edge.Origin)
	}
	node := graph_testutil.Node(t, context.Background(), g, canonicalToID)
	if node == nil {
		t.Fatal("expected structured stdlib receiver node to exist")
	}
	if node.TypeName != "ResponseWriter" {
		t.Fatalf("expected receiver type ResponseWriter, got %q", node.TypeName)
	}
	if node.ModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("expected node standard-library class, got %v", node.ModuleClass)
	}
}
func TestSynthesizeExternalCalls_RetargetsStructuredStdlibReceiverCall(t *testing.T) {
	ctx := context.Background()
	g := newPassStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	callerTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "Handler", FilePath: "main.go",
		Language: basetypes.LanguageGo, ScopeID: scopeID, IsResolved: true,
	}
	caller := makeTestNode(callerTarget.InitToNodeID(), basetypes.KindFunction, "Handler", "main.go")
	caller.ScopeID = scopeID
	caller.WorkspaceID = "workspace"
	caller.RepoPrefix = "repo"
	caller.ProjectID = "."
	if err := g.AddNodeContext(ctx, caller); err != nil {
		t.Fatal(err)
	}
	withoutScope := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "Write",
		PkgName:    "net/http",
		TypeName:   "ResponseWriter",
		Language:   basetypes.LanguageGo,
		IsResolved: false,
	}.InitToNodeID()
	materialized := &basetypes.Node{
		ID:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, ScopeID: scopeID, IsResolved: true}.InitToNodeID(),
		Kind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: ".", ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
	}
	if err := g.AddNodeContext(ctx, materialized); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{
		From:              caller.ID,
		To:                withoutScope,
		Kind:              basetypes.EdgeCalls,
		TargetModuleClass: basetypes.ModuleStandardLibrary,
		ResolutionState:   basetypes.ResolutionExternal,
		SourceFile:        "main.go",
		Origin:            basetypes.OriginASTResolved,
	}
	if err := g.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if _, err := SynthesizeExternalCalls(ctx, g); err != nil {
		t.Fatal(err)
	}
	want := basetypes.ToNode{
		NodeKind:   basetypes.KindMethod,
		Name:       "Write",
		QualName:   "net/http.ResponseWriter.Write",
		PkgName:    "net/http",
		TypeName:   "ResponseWriter",
		Language:   basetypes.LanguageGo,
		ScopeID:    caller.ScopeID,
		IsResolved: true,
	}.NativeNodeID()
	if edge.To != want {
		t.Fatalf("structured stdlib receiver target = %s, want %s", edge.To, want)
	}
	if graph_testutil.Node(t, ctx, g, want) == nil {
		t.Fatal("expected canonical structured stdlib receiver node")
	}
	incoming, err := g.GetInEdgesContext(ctx, want)
	if err != nil {
		t.Fatal(err)
	}
	if len(incoming) != 1 || incoming[0].From != caller.ID {
		t.Fatalf("canonical receiver incoming edges = %#v, want one edge from %s", incoming, caller.ID)
	}
}
func TestInferImplements_Basic(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("MyType", basetypes.KindType, "MyType", "types.go"))
	g.AddNodeContext(context.Background(), makeTestNode("MyIface", basetypes.KindInterface, "MyIface", "types.go"))
	g.AddNodeContext(context.Background(), makeTestNode("MyType.Method1", basetypes.KindMethod, "Method1", "types.go"))
	g.AddNodeContext(context.Background(), makeTestNode("MyIface.Method1", basetypes.KindMethod, "Method1", "types.go"))
	count := mustInferImplements(t, context.Background(), g)
	if count < 0 {
		t.Fatalf("InferImplements should not return negative, got %d", count)
	}
}

// TestInferImplements_GoRequiresMatchingMethodSignatures rejects name-only matches and accepts no-result methods.
func TestInferImplements_GoRequiresMatchingMethodSignatures(t *testing.T) {
	store := newPassStore()
	nodes := []*basetypes.Node{
		{ID: "shell", Kind: basetypes.KindType, Name: "Shell", FilePath: "shell.go", Language: basetypes.LanguageGo},
		{ID: "shell::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Shell", FilePath: "shell.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaSignature: "func (Shell) Run(value string) error"}},
		{ID: "shell::Close", Kind: basetypes.KindMethod, Name: "Close", TypeName: "Shell", FilePath: "shell.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaSignature: "func (Shell) Close()"}},
		{ID: "closer", Kind: basetypes.KindInterface, Name: "Closer", FilePath: "closer.go", Language: basetypes.LanguageGo},
		{ID: "closer::Close", Kind: basetypes.KindMethod, Name: "Close", TypeName: "Closer", FilePath: "closer.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaSignature: "func (Closer) Close()"}},
		{ID: "runner", Kind: basetypes.KindInterface, Name: "Runner", FilePath: "runner.go", Language: basetypes.LanguageGo},
		{ID: "runner::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", FilePath: "runner.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaSignature: "func (Runner) Run(input string) error"}},
		{ID: "context-runner", Kind: basetypes.KindInterface, Name: "ContextRunner", FilePath: "context_runner.go", Language: basetypes.LanguageGo},
		{ID: "context-runner::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "ContextRunner", FilePath: "context_runner.go", Language: basetypes.LanguageGo, Meta: map[string]any{basetypes.MetaSignature: "func (ContextRunner) Run(context.Context) error"}},
	}
	for _, node := range nodes {
		if err := store.AddNodeContext(t.Context(), node); err != nil {
			t.Fatal(err)
		}
	}
	if got := mustInferImplements(t, t.Context(), store); got != 2 {
		t.Fatalf("InferImplements count = %d, want matching result and no-result signatures only", got)
	}
	edges := graph_testutil.OutEdges(t, t.Context(), store, "shell")
	gotTargets := make(map[string]bool, len(edges))
	for _, edge := range edges {
		gotTargets[edge.To] = true
	}
	if len(edges) != 2 || !gotTargets["runner"] || !gotTargets["closer"] {
		t.Fatalf("Go implements targets = %#v, want runner and closer", edges)
	}
}

func TestInferImplements_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := mustInferImplements(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}

// TestInferImplements_DuplicateInterfaceNames verifies same-name interfaces use stable IDs.
func TestInferImplements_DuplicateInterfaceNames(t *testing.T) {
	build := func(reverse bool) *graph_memory.Graph {
		g := newPassStore()
		nodes := []*basetypes.Node{
			{ID: "impl", Kind: basetypes.KindType, Name: "Runner", FilePath: "impl.go"},
			{ID: "impl::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "Runner", FilePath: "impl.go"},
			{ID: "iface-a", Kind: basetypes.KindInterface, Name: "VulnRunner", FilePath: "a.go"},
			{ID: "iface-a::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "VulnRunner", FilePath: "a.go"},
			{ID: "iface-b", Kind: basetypes.KindInterface, Name: "VulnRunner", FilePath: "b.go"},
			{ID: "iface-b::Run", Kind: basetypes.KindMethod, Name: "Run", TypeName: "VulnRunner", FilePath: "b.go"},
		}
		if reverse {
			for i := len(nodes) - 1; i >= 0; i-- {
				g.AddNodeContext(context.Background(), nodes[i])
			}
		} else {
			for _, node := range nodes {
				g.AddNodeContext(context.Background(), node)
			}
		}
		return g
	}
	stores := []*graph_memory.Graph{build(false), build(true)}
	for _, store := range stores {
		if got := mustInferImplements(t, context.Background(), store); got != 1 {
			t.Fatalf("InferImplements count = %d, want 1", got)
		}
	}
	for _, store := range stores {
		edges := graph_testutil.OutEdges(t, context.Background(), store, "impl")
		if len(edges) != 1 || edges[0].To != "iface-a" {
			t.Fatalf("implements target = %v, want iface-a", edges)
		}
	}
}
func TestResolveSpeculativeDispatch_EmptyGraph(t *testing.T) {
	g := newPassStore()
	count := mustResolveSpeculativeDispatch(t, context.Background(), g)
	if count != 0 {
		t.Fatalf("expected 0 for empty graph, got %d", count)
	}
}
func TestResolveSpeculativeDispatch_NilStore(t *testing.T) {
	count := mustResolveSpeculativeDispatch(t, context.Background(), nil)
	if count != 0 {
		t.Fatalf("expected 0 for nil store, got %d", count)
	}
}
func TestResolveSpeculativeDispatch_WithSpeculativeShape(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	g.AddNodeContext(context.Background(), makeTestNode("target", basetypes.KindFunction, "Target", "target.go"))
	edge := &basetypes.Edge{
		From: "fn", To: makeUnresolvedBareName("Target"), Kind: basetypes.EdgeCalls,
		SourceFile: "main.go", Meta: map[string]any{
			basetypes.MetaDynShape: "computed_member", basetypes.MetaDynKey: "Target",
		},
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustResolveSpeculativeDispatch(t, context.Background(), g)
	if count < 0 {
		t.Fatalf("expected non-negative count, got %d", count)
	}
}
func TestWalkFileUnresolvedEdges_Basic(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn1", To: makeUnresolvedBareName("helper"), Kind: basetypes.EdgeCalls})
	count := 0
	WalkFileUnresolvedEdges(context.Background(), g, "app.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 1 {
		t.Fatalf("expected 1 unresolved edge, got %d", count)
	}
}
func TestWalkFileUnresolvedEdges_NoUnResolved(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn1", To: "resolved_target", Kind: basetypes.EdgeCalls})
	count := 0
	WalkFileUnresolvedEdges(context.Background(), g, "app.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 0 {
		t.Fatalf("expected 0 unresolved edges, got %d", count)
	}
}
func TestWalkFileUnresolvedEdges_WrongFile(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn1", basetypes.KindFunction, "Handler", "app.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "fn1", To: makeUnresolvedBareName("helper"), Kind: basetypes.EdgeCalls})
	count := 0
	WalkFileUnresolvedEdges(context.Background(), g, "other.go", func(e *basetypes.Edge, oldTo string) bool {
		count++
		return true
	})
	if count != 0 {
		t.Fatalf("expected 0 edges for wrong file, got %d", count)
	}
}
func TestBindBareName_RewritesTypedUnresolvedTarget(t *testing.T) {
	g := newPassStore()
	owner := "pkg/foo.go::Handler"
	g.AddNodeContext(context.Background(), makeTestNode(owner, basetypes.KindFunction, "Handler", "pkg/foo.go"))
	paramID := makeResolvedBinding(basetypes.KindParam, "req", "pkg/foo.go", 1)
	g.AddNodeContext(context.Background(), makeTestNode(paramID, basetypes.KindParam, "req", "pkg/foo.go"))
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: paramID, To: owner, Kind: basetypes.EdgeParamOf})
	edge := &basetypes.Edge{From: owner, To: makeUnresolvedNamed(basetypes.KindLocal, "req"), Kind: basetypes.EdgeReads}
	g.AddEdgeContext(context.Background(), edge)
	count := mustBindBareNameScopeRefs(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 rewrite, got %d", count)
	}
	if edge.To != paramID {
		t.Fatalf("expected typed target to bind to param %s, got %s", paramID, edge.To)
	}
}
func TestResolveSpeculativeDispatch_TreatsCanonicalUnresolvedAsUnresolved(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), makeTestNode("fn", basetypes.KindFunction, "Caller", "main.go"))
	g.AddNodeContext(context.Background(), makeTestNode("target", basetypes.KindFunction, "Target", "target.go"))
	edge := &basetypes.Edge{
		From:       "fn",
		To:         makeUnresolvedBareName("Target"),
		Kind:       basetypes.EdgeCalls,
		SourceFile: "main.go",
		Meta: map[string]any{
			basetypes.MetaDynShape: "computed_member",
			basetypes.MetaDynKey:   "Target",
		},
	}
	g.AddEdgeContext(context.Background(), edge)
	count := mustResolveSpeculativeDispatch(t, context.Background(), g)
	if count != 1 {
		t.Fatalf("expected 1 speculative edge, got %d", count)
	}
}
func TestGuardCrossPackageCalls_IgnoresCanonicalExternalImportTargets(t *testing.T) {
	g := newPassStore()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "file", Kind: basetypes.KindFile, Name: "main.go", FilePath: "main.go"})
	externalImportTo := basetypes.ToNode{
		NodeKind:   basetypes.KindModule,
		Name:       "fmt",
		PkgName:    "fmt",
		Language:   basetypes.LanguageGo,
		IsResolved: true,
	}.InitToNodeID()
	g.AddEdgeContext(context.Background(), &basetypes.Edge{From: "file", To: externalImportTo, Kind: basetypes.EdgeDependsOnModule, SourceFile: "main.go"})
	closure := mustBuildImportClosure(t, g)
	if dirs, ok := closure["main.go"]; ok && len(dirs) > 1 {
		t.Fatalf("expected no external import directory expansion, got %d dirs", len(dirs))
	}
}
