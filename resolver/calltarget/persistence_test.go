package calltarget

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/resolver/callablepolicy"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

func TestCallableAttributesPersistAcrossBackends(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "callable-attributes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	tests := []struct {
		name string
		add  func(*basetypes.Node) error
		get  func(string) (*basetypes.Node, error)
	}{
		{name: "memory", add: func(node *basetypes.Node) error { return memory.AddNodeContext(ctx, node) }, get: func(id string) (*basetypes.Node, error) { return memory.GetNodeContext(ctx, id) }},
		{name: "sqlite", add: func(node *basetypes.Node) error { return sqlite.AddNodeContext(ctx, node) }, get: func(id string) (*basetypes.Node, error) { return sqlite.GetNodeContext(ctx, id) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := &basetypes.Node{ID: "callable-" + tt.name, Kind: basetypes.KindMethod, Name: "Run", AccessBoundaryState: basetypes.AccessBoundaryStateComplete, Meta: map[string]any{
				basetypes.MetaVisibility: basetypes.VisibilityProtectedInternal,
				basetypes.MetaIsStatic:   true, basetypes.MetaIsConstructor: false, basetypes.MetaIsExported: true,
			}}
			callable.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: "app", Identity: "workspace::repo::project", Origin: basetypes.AccessBoundaryOriginContainer})
			if err := tt.add(node); err != nil {
				t.Fatal(err)
			}
			got, err := tt.get(node.ID)
			if err != nil {
				t.Fatal(err)
			}
			boundaries := callable.AccessBoundaries(got)
			if got == nil || got.Meta[basetypes.MetaVisibility] != basetypes.VisibilityProtectedInternal || got.Meta[basetypes.MetaIsStatic] != true || got.Meta[basetypes.MetaIsConstructor] != false || got.Meta[basetypes.MetaIsExported] != true || len(boundaries) != 1 || boundaries[0].Root != "app" || boundaries[0].Identity != "workspace::repo::project" {
				t.Fatalf("persisted callable attributes = %#v", got)
			}
		})
	}
}

// TestGoUnexportedMethodPolicyAcrossBackends verifies package visibility after graph round trips.
func TestGoUnexportedMethodPolicyAcrossBackends(t *testing.T) {
	ctx := context.Background()
	memory := graph_memory.New()
	sqlite, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "go-method-policy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlite.Close() })
	stores := []struct {
		name string
		add  func(*basetypes.Node) error
		get  func(string) (*basetypes.Node, error)
	}{
		{name: "memory", add: func(node *basetypes.Node) error { return memory.AddNodeContext(ctx, node) }, get: func(id string) (*basetypes.Node, error) { return memory.GetNodeContext(ctx, id) }},
		{name: "sqlite", add: func(node *basetypes.Node) error { return sqlite.AddNodeContext(ctx, node) }, get: func(id string) (*basetypes.Node, error) { return sqlite.GetNodeContext(ctx, id) }},
	}
	for _, store := range stores {
		t.Run(store.name, func(t *testing.T) {
			candidate := &basetypes.Node{ID: "candidate-" + store.name, Kind: basetypes.KindMethod, TypeName: "Service", Language: basetypes.LanguageGo, UnitID: "service", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityPrivate}}
			appendCallableBoundary(candidate, basetypes.AccessScopePackage)
			normalizeCallableAccessTest(candidate)
			if err := store.add(candidate); err != nil {
				t.Fatal(err)
			}
			persisted, err := store.get(candidate.ID)
			if err != nil {
				t.Fatal(err)
			}
			facts := callablepolicy.FactsFromNode(persisted, nil)
			for _, test := range []struct {
				unit string
				want callablepolicy.Compatibility
			}{{unit: "service", want: callablepolicy.Compatible}, {unit: "client", want: callablepolicy.Rejected}} {
				caller := &basetypes.Node{Language: basetypes.LanguageGo, UnitID: test.unit}
				if got := callablepolicy.Evaluate(callablepolicy.ContextFromNodes(nil, caller, basetypes.LanguageGo, callablepolicy.OptionalBool{}), facts).Compatibility; got != test.want {
					t.Fatalf("unit %q compatibility = %v, want %v", test.unit, got, test.want)
				}
			}
		})
	}
}

func TestResolveAllPersistsParserMetaCleanup(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "resolver.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	edge := &basetypes.Edge{
		From: "caller", To: "target", Kind: basetypes.EdgeCalls,
		Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{
			basetypes.MetaResolverReason: basetypes.ResolverReasonCrossFileOrDynamic,
		},
	}
	if err := store.AddBatchContext(ctx, []*basetypes.Node{
		makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "pkg"),
		makeNode("target", basetypes.KindFunction, "Target", "target.go", "pkg"),
	}, []*basetypes.Edge{edge}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(store).ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if _, ok := got.Meta[basetypes.MetaResolverReason]; ok {
		t.Fatalf("persisted edge retained resolver reason: %v", got.Meta)
	}
}
func TestBuiltinNodePersistsConcreteKindAndLayer(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "builtin.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	nodeID := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query",
		TypeName: "Request", Language: basetypes.LanguageGo, SystemLayer: basetypes.SystemLayerBuiltin, IsResolved: true,
	}.ToNodeID()
	node := &basetypes.Node{
		ID: nodeID, Kind: basetypes.KindMethod, Name: "Query",
		TypeName: "Request", Language: basetypes.LanguageGo,
		ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, SystemLayer: basetypes.SystemLayerBuiltin,
	}
	if err := store.AddNodeContext(ctx, node); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetNodeContext(ctx, nodeID)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Kind != basetypes.KindMethod || got.SystemLayer != basetypes.SystemLayerBuiltin || got.Meta != nil {
		t.Fatalf("persisted builtin node = %#v", got)
	}
}
func TestResolveAllPersistsSameTargetDataflowPromotion(t *testing.T) {
	ctx := context.Background()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "dataflow.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	targetID := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "exec", Method: "exec", PkgName: "common", TypeName: "Parent", IsResolved: true}.ToNodeID()
	argCall := &basetypes.Edge{
		From: "caller", To: targetID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 10,
		TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginASTResolved,
	}
	arg := &basetypes.Edge{
		From: "argument", To: targetID, Kind: basetypes.EdgeArgOf, SourceFile: "main.go", Line: 10,
		Origin: basetypes.OriginTextMatched,
	}
	returnCall := &basetypes.Edge{
		From: "caller", To: "return-target", Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 20,
		TargetModuleClass: basetypes.ModuleDependency, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginASTResolved,
	}
	result := &basetypes.Edge{
		From: "return-target", To: "result", Kind: basetypes.EdgeReturnsTo, SourceFile: "main.go", Line: 20,
		Origin: basetypes.OriginTextMatched,
	}
	if err := store.AddBatchContext(ctx, []*basetypes.Node{
		makeNode("caller", basetypes.KindFunction, "Caller", "main.go", "pkg"),
		makeNode(targetID, basetypes.KindMethod, "exec", "target.go", "pkg"),
		makeNode("return-target", basetypes.KindMethod, "ReturnTarget", "target.go", "pkg"),
		makeNode("argument", basetypes.KindLocal, "argument", "main.go", "pkg"),
		makeNode("result", basetypes.KindLocal, "result", "main.go", "pkg"),
	}, []*basetypes.Edge{argCall, arg, returnCall, result}); err != nil {
		t.Fatal(err)
	}
	if _, err := New(store).ResolveAllResult(ctx); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"argument", "return-target"} {
		got := graph_testutil.OutEdges(t, ctx, store, from)[0]
		if got.TargetModuleClass != basetypes.ModuleDependency || got.ResolutionState != basetypes.ResolutionExternal || got.Origin != basetypes.OriginASTResolved {
			t.Fatalf("persisted dataflow promotion for %s = %#v", from, got)
		}
	}
}
