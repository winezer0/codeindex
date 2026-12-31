package passes

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

func openPersistenceStore(t *testing.T) *graph_sqlite.Store {
	t.Helper()
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "passes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}
func TestNormalizeExternalCallProvenancePersistsAttributes(t *testing.T) {
	ctx := context.Background()
	store := openPersistenceStore(t)
	if err := store.AddNodeContext(ctx, makeTestNode("caller", basetypes.KindFunction, "Caller", "main.go")); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{
		From: "caller",
		To:   basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "Query", Method: "Query", PkgName: "database/sql", TypeName: "DB", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID(),
		Kind: basetypes.EdgeCalls, SourceFile: "main.go", Origin: basetypes.OriginTextMatched,
	}
	if err := store.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if count, err := NormalizeExternalCallProvenance(ctx, store); err != nil || count != 1 {
		t.Fatalf("NormalizeExternalCallProvenance = %d, %v", count, err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.TargetModuleClass != basetypes.ModuleStandardLibrary || got.Origin != basetypes.OriginASTInferred {
		t.Fatalf("persisted provenance = %#v", got)
	}
}

func TestNormalizeExternalPersistenceTargetAddsQualNameBeforeID(t *testing.T) {
	target := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", PkgName: "net/http",
		TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true,
	}
	normalizeExternalPersistenceTarget(&target)
	if target.QualName != "net/http.ResponseWriter.Write" {
		t.Fatalf("QualName = %q", target.QualName)
	}
	parsed := basetypes.ToNodeFromID(target.InitToNodeID())
	if parsed.QualName != target.QualName {
		t.Fatalf("ID qualified name = %q, target = %q", parsed.QualName, target.QualName)
	}
}
func TestGuardCrossPackageCallsPersistsRollback(t *testing.T) {
	ctx := context.Background()
	store := openPersistenceStore(t)
	targetID := basetypes.ToNode{Name: "Target"}.InitToNodeID()
	for _, node := range []*basetypes.Node{
		{ID: "caller-file", Kind: basetypes.KindFile, Name: "caller.go", FilePath: "a/caller.go"},
		{ID: "target-file", Kind: basetypes.KindFile, Name: "target.go", FilePath: "b/target.go"},
		{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "a/caller.go"},
		{ID: targetID, Kind: basetypes.KindFunction, Name: "Target", FilePath: "b/target.go"},
	} {
		if err := store.AddNodeContext(ctx, node); err != nil {
			t.Fatal(err)
		}
	}
	edge := &basetypes.Edge{From: "caller", To: targetID, Kind: basetypes.EdgeCalls, SourceFile: "a/caller.go", Origin: basetypes.OriginASTInferred}
	if err := store.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if count, err := GuardCrossPackageCalls(ctx, store); err != nil || count != 1 {
		t.Fatalf("GuardCrossPackageCalls = %d, %v", count, err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Origin != basetypes.OriginSpeculative {
		t.Fatalf("persisted rollback = %#v", got)
	}
	if got.Meta[basetypes.MetaResolverReason] != basetypes.ResolverReasonCrossFileOrDynamic {
		t.Fatalf("persisted rollback metadata = %#v", got.Meta)
	}
}
func TestResolveLanguageBuiltinsPersistsRewriteAttributes(t *testing.T) {
	ctx := context.Background()
	store := openPersistenceStore(t)
	if err := store.AddNodeContext(ctx, &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "Caller", FilePath: "main.py", Language: basetypes.LanguagePython}); err != nil {
		t.Fatal(err)
	}
	edge := &basetypes.Edge{
		From: "caller",
		Kind: basetypes.EdgeCalls, SourceFile: "main.py",
	}
	edge.SetTarget(basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "print", Language: basetypes.LanguagePython})
	if err := store.AddEdgeContext(ctx, edge); err != nil {
		t.Fatal(err)
	}
	if count, err := ResolveLanguageBuiltins(ctx, store); err != nil || count != 0 {
		t.Fatalf("ResolveLanguageBuiltins filtered call = %d, %v", count, err)
	}
	if got := graph_testutil.OutEdges(t, ctx, store, "caller"); len(got) != 0 {
		t.Fatalf("expected filtered builtin edge to be removed, got %d edges", len(got))
	}
}
func TestSynthesizeExternalCallsPersistsCanonicalAttributes(t *testing.T) {
	ctx := context.Background()
	store := openPersistenceStore(t)
	target := basetypes.ToNode{
		NodeKind: basetypes.KindMethod, Name: "Write", Method: "Write", PkgName: "net/http",
		TypeName: "ResponseWriter", Language: basetypes.LanguageGo, IsResolved: true,
	}.InitToNodeID()
	if err := store.AddNodeContext(ctx, &basetypes.Node{
		ID: target, Kind: basetypes.KindMethod, Name: "Write", PkgName: "net/http", TypeName: "ResponseWriter",
		Language: basetypes.LanguageGo, ModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal,
		Meta: map[string]any{basetypes.MetaSynthetic: true, basetypes.MetaExternalCall: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddEdgeContext(ctx, &basetypes.Edge{
		From: "caller", To: target, Kind: basetypes.EdgeCalls, SourceFile: "main.go",
		TargetModuleClass: basetypes.ModuleStandardLibrary, ResolutionState: basetypes.ResolutionExternal, Origin: basetypes.OriginTextMatched,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := SynthesizeExternalCalls(ctx, store); err != nil {
		t.Fatal(err)
	}
	got := graph_testutil.OutEdges(t, ctx, store, "caller")[0]
	if got.Origin != basetypes.OriginASTInferred {
		t.Fatalf("persisted canonical external edge = %#v", got)
	}
}
