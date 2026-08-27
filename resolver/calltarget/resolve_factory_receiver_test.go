package calltarget

import (
	"context"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/codeindex/scope"

	"github.com/winezer0/parser/basetypes"
)

// TestResolveMethodCall_GoStdlibReceiverCatalog materializes an exact imported Go receiver method.
func TestResolveMethodCall_GoStdlibReceiverCatalog(t *testing.T) {
	store := newTestStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{
		ID: "fn_handler", Kind: basetypes.KindFunction, Name: "Handler",
		FilePath: "pkg/handler.go", PkgName: "pkg", Language: basetypes.LanguageGo,
		WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID,
	})
	argCount := basetypes.ArityPtr(basetypes.ExactArity(1))
	target := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write",
		PkgName: "net/http", Language: basetypes.LanguageGo, ArgCount: argCount,
		IsResolved: false,
	}
	call := makeEdge(caller.ID, target.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile = caller.FilePath
	call.Line = 12
	call.ArgCount = argCount
	call.Meta = map[string]any{
		basetypes.MetaImportPath:    "net/http",
		basetypes.MetaImportedName:  "Write",
		basetypes.MetaReceiverType:  "ResponseWriter",
		basetypes.MetaBindingOrigin: basetypes.OriginASTResolved,
	}

	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller}, []*basetypes.Edge{call}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected stdlib receiver resolution")
	}

	resolved := findCallEdge(store, caller.ID)
	if resolved == nil || basetypes.IsUnresolvedTarget(resolved.To) {
		t.Fatalf("expected canonical ResponseWriter.Write target, got %#v", resolved)
	}
	node := graph_testutil.Node(t, context.Background(), store, resolved.To)
	if node == nil {
		t.Fatalf("resolved target node missing: %s", resolved.To)
	}
	if node.QualName != "net/http.ResponseWriter.Write" || node.PkgName != "net/http" ||
		node.TypeName != "ResponseWriter" || node.Name != "Write" || node.ModuleClass != basetypes.ModuleStandardLibrary {
		t.Fatalf("unexpected stdlib receiver node: %#v", node)
	}
	if node.ArgCount == nil || node.ArgCount.String() != "1" {
		t.Fatalf("expected argument count 1, got %#v", node.ArgCount)
	}
	if resolved.TargetModuleClass != basetypes.ModuleStandardLibrary || resolved.Origin != basetypes.OriginASTResolved {
		t.Fatalf("unexpected edge provenance: %#v", resolved)
	}
}

func TestResolveMethodCall_UsesCatalogArityForReceiverNodeID(t *testing.T) {
	store := newTestStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{ID: "fn_query", Kind: basetypes.KindFunction, Name: "Query", FilePath: "pkg/query.go", PkgName: "pkg", Language: basetypes.LanguageGo, ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"})
	callArgs := basetypes.ArityPtr(basetypes.ExactArity(3))
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query", PkgName: "database/sql", Language: basetypes.LanguageGo, ArgCount: callArgs}
	call := makeEdge(caller.ID, target.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile, call.Line, call.ArgCount = caller.FilePath, 12, callArgs
	call.Meta = map[string]any{basetypes.MetaImportPath: "database/sql", basetypes.MetaReceiverType: "DB"}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller}, []*basetypes.Edge{call}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected stdlib receiver resolution")
	}
	resolved := findCallEdge(store, caller.ID)
	if resolved == nil {
		t.Fatal("resolved call edge missing")
	}
	node := graph_testutil.Node(t, context.Background(), store, resolved.To)
	if node == nil || node.ArgCount == nil || node.ArgCount.String() != "1..*" {
		t.Fatalf("receiver node must use catalog arity, got %#v", node)
	}
	if resolved.ArgCount == nil || resolved.ArgCount.String() != "3" {
		t.Fatalf("call edge must retain actual arity, got %#v", resolved.ArgCount)
	}
}

// TestResolveMethodCall_FromFactoryReturnBindsSQLDB verifies receiver inference from an unresolved method target.
func TestResolveMethodCall_FromFactoryReturnBindsSQLDB(t *testing.T) {
	store := newTestStore()
	caller := makeNode("fn_handler", basetypes.KindFunction, "BadQueryUser", "pkg/handler.go", "unsafe")
	db := makeNode("local_db", basetypes.KindLocal, "db", "pkg/handler.go", "unsafe")
	open := &basetypes.Node{
		ID:              "stdlib_sql_open",
		Kind:            basetypes.KindFunction,
		Name:            "Open",
		PkgName:         "database/sql",
		Language:        basetypes.LanguageGo,
		ModuleClass:     basetypes.ModuleStandardLibrary,
		ResolutionState: basetypes.ResolutionExternal,
	}
	queryTarget := basetypes.ToNode{
		NodeKind:    basetypes.KindMethod,
		Name:        "QueryContext",
		Method:      "QueryContext",
		PkgName:     "unsafe",
		Language:    basetypes.LanguageGo,
		IsResolved:  false,
		RepoPrefix:  caller.RepoPrefix,
		WorkspaceID: caller.WorkspaceID,
		ProjectID:   caller.ProjectID,
	}
	call := makeEdge(caller.ID, queryTarget.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile = "pkg/handler.go"
	call.Line = 22
	call.Origin = basetypes.OriginASTInferred
	call.Meta = map[string]any{basetypes.MetaReceiver: "db"}
	returnsTo := makeEdge(open.ID, db.ID, basetypes.EdgeReturnsTo)
	returnsTo.SourceFile = "pkg/handler.go"
	returnsTo.Line = 12

	store.AddBatchContext(context.Background(),
		[]*basetypes.Node{caller, db, open},
		[]*basetypes.Edge{
			{From: db.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf, SourceFile: "pkg/handler.go", Line: 12},
			returnsTo,
			call,
		},
	)

	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected factory receiver resolution")
	}
	resolved := graph_testutil.OutEdges(t, context.Background(), store, caller.ID)
	for _, edge := range resolved {
		if edge.Kind != basetypes.EdgeCalls {
			continue
		}
		node := graph_testutil.Node(t, context.Background(), store, edge.To)
		if node != nil && node.QualName == "database/sql.DB.QueryContext" {
			return
		}
	}
	t.Fatal("expected database/sql.DB.QueryContext target")
}

func TestResolveMethodCall_FromThirdPartyFactoryUsesExternalCatalog(t *testing.T) {
	store := newTestStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{ID: "fn_gin", Kind: basetypes.KindFunction, Name: "Register", FilePath: "pkg/routes.go", PkgName: "routes", Language: basetypes.LanguageGo, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	factory := canonicalScopedNode(&basetypes.Node{ID: "gin_default", Kind: basetypes.KindFunction, Name: "Default", PkgName: "github.com/gin-gonic/gin", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleDependency, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	localID := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "engine", ScopeID: scopeID, IsResolved: false}.ToNodeID()
	localID = basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "engine", ScopeID: scopeID, IsResolved: true}.ToNodeID()
	argCount := basetypes.ArityPtr(basetypes.ExactArity(2))
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "GET", Method: "GET", Language: basetypes.LanguageGo, IsResolved: false, ArgCount: argCount}
	call := makeEdge(caller.ID, target.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile, call.Line, call.ArgCount = caller.FilePath, 20, argCount
	call.Meta = map[string]any{basetypes.MetaReceiver: "engine"}
	returnsTo := makeEdge(factory.ID, localID, basetypes.EdgeReturnsTo)
	returnsTo.SourceFile, returnsTo.Line = caller.FilePath, 10
	memberOf := makeEdge(localID, caller.ID, basetypes.EdgeMemberOf)
	memberOf.SourceFile, memberOf.Line = caller.FilePath, 10
	local := &basetypes.Node{ID: localID, Kind: basetypes.KindLocal, Name: "engine", ScopeID: scopeID, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project"}
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller, factory, local}, []*basetypes.Edge{returnsTo, memberOf, call}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected third-party factory receiver resolution")
	}
	resolved := findCallEdge(store, caller.ID)
	if resolved == nil {
		t.Fatal("resolved call edge missing")
	}
	node := graph_testutil.Node(t, context.Background(), store, resolved.To)
	if node == nil || node.QualName != "github.com/gin-gonic/gin.Engine.GET" {
		t.Fatalf("unexpected third-party receiver target: %#v", node)
	}
	if node.ModuleClass != basetypes.ModuleDependency || resolved.TargetModuleClass != basetypes.ModuleDependency || resolved.Origin != basetypes.OriginASTInferred {
		t.Fatalf("unexpected third-party provenance: node=%#v edge=%#v", node, resolved)
	}
}

func TestResolveMethodCall_FromFactoryReturnWithoutLocalNode(t *testing.T) {
	store := newTestStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{ID: "fn_handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/handler.go", PkgName: "unsafe", Language: basetypes.LanguageGo, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	open := canonicalScopedNode(&basetypes.Node{ID: "stdlib_sql_open", Kind: basetypes.KindFunction, Name: "Open", PkgName: "database/sql", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	localID := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "db", ScopeID: scopeID, IsResolved: false}.ToNodeID()
	argCount := basetypes.ArityPtr(basetypes.ExactArity(2))
	target := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext", Language: basetypes.LanguageGo, IsResolved: false, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(2))}
	call := makeEdge(caller.ID, target.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile, call.Line, call.ArgCount = caller.FilePath, 22, target.ArgCount
	call.Meta = map[string]any{basetypes.MetaReceiver: "db"}
	returnsTo := makeEdge(open.ID, localID, basetypes.EdgeReturnsTo)
	returnsTo.SourceFile, returnsTo.Line, returnsTo.ArgCount = caller.FilePath, 12, argCount
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller, open}, []*basetypes.Edge{returnsTo, call}); err != nil {
		t.Fatal(err)
	}
	if count := mustResolveAll(t, New(store)); count == 0 {
		t.Fatal("expected factory receiver resolution without local node")
	}
	resolved := findCallEdge(store, caller.ID)
	if resolved == nil {
		t.Fatal("resolved call edge missing")
	}
	node := graph_testutil.Node(t, context.Background(), store, resolved.To)
	if node == nil || node.QualName != "database/sql.DB.QueryContext" {
		t.Fatalf("factory target = %#v, want database/sql.DB.QueryContext", node)
	}
	if resolved.Meta[basetypes.MetaImportPath] != "database/sql" {
		t.Fatalf("import path = %v, want database/sql", resolved.Meta[basetypes.MetaImportPath])
	}
}

// TestResolveMethodCall_FromAmbiguousFactoryBindingsKeepsBoundary rejects a missing receiver name when two factory values are in scope.
func TestResolveMethodCall_FromAmbiguousFactoryBindingsKeepsBoundary(t *testing.T) {
	store := newTestStore()
	scopeID, err := scope.BuildScopeID("workspace", "repo", "project")
	if err != nil {
		t.Fatal(err)
	}
	caller := canonicalScopedNode(&basetypes.Node{ID: "fn_handler", Kind: basetypes.KindFunction, Name: "Handler", FilePath: "pkg/handler.go", PkgName: "unsafe", Language: basetypes.LanguageGo, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	open := canonicalScopedNode(&basetypes.Node{ID: "stdlib_sql_open", Kind: basetypes.KindFunction, Name: "Open", PkgName: "database/sql", Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: scopeID})
	db1 := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "db1", ScopeID: scopeID, IsResolved: false}.ToNodeID()
	db2 := basetypes.ToNode{NodeKind: basetypes.KindLocal, Name: "db2", ScopeID: scopeID, IsResolved: false}.ToNodeID()
	callTarget := basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "QueryContext", Method: "QueryContext", Language: basetypes.LanguageGo, IsResolved: false, ArgCount: basetypes.ArityPtr(basetypes.ExactArity(2))}
	call := makeEdge(caller.ID, callTarget.ToNodeID(), basetypes.EdgeCalls)
	call.SourceFile, call.Line, call.ArgCount = caller.FilePath, 30, callTarget.ArgCount
	returns1 := makeEdge(open.ID, db1, basetypes.EdgeReturnsTo)
	returns1.SourceFile, returns1.Line = caller.FilePath, 10
	returns2 := makeEdge(open.ID, db2, basetypes.EdgeReturnsTo)
	returns2.SourceFile, returns2.Line = caller.FilePath, 20
	if err := store.AddBatchContext(context.Background(), []*basetypes.Node{caller, open}, []*basetypes.Edge{returns1, returns2, call}); err != nil {
		t.Fatal(err)
	}
	mustResolveAll(t, New(store))
	resolved := findCallEdge(store, caller.ID)
	if resolved == nil || !basetypes.IsCanonicalUnresolvedTarget(resolved.To) {
		t.Fatalf("ambiguous factory call must remain unresolved: %#v", resolved)
	}
	if resolved.Meta[basetypes.MetaImportPath] != nil {
		t.Fatal("ambiguous factory call must not receive an import path")
	}
}
