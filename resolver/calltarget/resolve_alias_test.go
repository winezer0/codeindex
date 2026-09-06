package calltarget

import (
	"context"
	"github.com/winezer0/parser/tsemitter"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// TestResolveExternalImportAliasRemainsBoundary verifies that external aliases do not bind to local same-name functions.
func TestResolveExternalImportAliasDoesNotBindLocalName(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "main.ts"}
	local := &basetypes.Node{ID: "local-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "local.ts"}
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), local)
	store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: caller.ID, To: "external-module", Kind: basetypes.EdgeImports,
		SourceFile: "main.ts", TargetModuleClass: basetypes.ModuleDependency, Alias: "runService",
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "external-sdk",
		},
	})
	callTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "runService",
		Language: basetypes.LanguageTypeScript, IsResolved: false,
	}
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: "main.ts", FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: callTarget, Kind: basetypes.EdgeCalls, Line: 2})
	store.AddEdgeContext(context.Background(), call)
	persistResolverTestImport(t, store, resolverTestImport{filePath: "main.ts", language: basetypes.LanguageTypeScript, importPath: "external-sdk", localName: "runService", importedName: "execute", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleDependency})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	imported, ok := ctx.importedSymbol("main.ts", "runService")
	require.True(t, ok)
	require.Equal(t, "external-sdk", imported.importPath)
	require.Equal(t, basetypes.ModuleDependency, imported.moduleClass)
	var resolvedCall *basetypes.Edge
	for _, edge := range graph_testutil.OutEdges(t, context.Background(), store, caller.ID) {
		if edge.Kind == basetypes.EdgeCalls {
			resolvedCall = edge
			break
		}
	}
	require.NotNil(t, resolvedCall)
	require.True(t, mustResolveEdge(t, New(store), ctx, resolvedCall))
	require.NotEqual(t, local.ID, resolvedCall.To)
	require.Equal(t, basetypes.ModuleDependency, resolvedCall.TargetModuleClass)
	target := basetypes.ToNodeFromID(resolvedCall.To)
	require.False(t, target.IsResolved, "target=%s parsed=%+v", resolvedCall.To, target)
	require.Equal(t, "external-sdk", target.PkgName)
	require.Equal(t, "execute", target.Name)
}

// TestResolveLocalImportAliasByPath verifies that local module aliases precisely locate same-name symbols via import path.
func TestResolveLocalImportAliasByPath(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/Main.kt"}
	wanted := &basetypes.Node{ID: "alpha-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "alpha/Service.kt"}
	decoy := &basetypes.Node{ID: "beta-execute", Kind: basetypes.KindFunction, Name: "execute", FilePath: "beta/Service.kt"}
	store.AddNodeContext(context.Background(), caller)
	store.AddNodeContext(context.Background(), wanted)
	store.AddNodeContext(context.Background(), decoy)
	store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: caller.ID, To: "alpha-module", Kind: basetypes.EdgeImports,
		SourceFile: "app/Main.kt", TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "runService",
		Meta: map[string]any{
			basetypes.MetaImportedName: "execute",
			basetypes.MetaImportPath:   "alpha",
		},
	})
	callTarget := basetypes.ToNode{
		NodeKind: basetypes.KindFunction, Name: "runService",
		Language: basetypes.LanguageKotlin, IsResolved: false,
	}
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: "app/Main.kt", FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: callTarget, Kind: basetypes.EdgeCalls, Line: 2})
	store.AddEdgeContext(context.Background(), call)
	persistResolverTestImport(t, store, resolverTestImport{filePath: "app/Main.kt", language: basetypes.LanguageKotlin, importPath: "alpha", localName: "runService", importedName: "execute", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	require.True(t, mustResolveEdge(t, New(store), ctx, call))
	require.Equal(t, wanted.ID, call.To)
	require.NotEqual(t, decoy.ID, call.To)
	require.False(t, basetypes.IsExternalEdge(call))
	require.Equal(t, basetypes.OriginASTResolved, call.Origin)
}
func TestResolveLocalImportAliasThroughReExport(t *testing.T) {
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/main.ts", Language: basetypes.LanguageTypeScript}
	barrel := &basetypes.Node{ID: "barrel-file", Kind: basetypes.KindFile, Name: "index.ts", FilePath: "app/index.ts", Language: basetypes.LanguageTypeScript}
	targetFile := &basetypes.Node{ID: "target-file", Kind: basetypes.KindFile, Name: "service.ts", FilePath: "app/service.ts", Language: basetypes.LanguageTypeScript}
	wanted := &basetypes.Node{ID: "service-run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app/service.ts", Language: basetypes.LanguageTypeScript}
	for _, node := range []*basetypes.Node{caller, barrel, targetFile, wanted} {
		require.NoError(t, store.AddNodeContext(context.Background(), node))
	}
	require.NoError(t, store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: caller.ID, To: barrel.ID, Kind: basetypes.EdgeImports, SourceFile: caller.FilePath,
		TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{
			basetypes.MetaImportedName: "run", basetypes.MetaImportPath: "./index",
		},
	}))
	reexportTarget := basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "./service", Name: "run", Language: basetypes.LanguageTypeScript, IsResolved: false}.ToNodeID()
	require.NoError(t, store.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: barrel.ID, To: reexportTarget, Kind: basetypes.EdgeReExports, SourceFile: barrel.FilePath,
		TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{
			basetypes.MetaImportPath: "./service", basetypes.MetaImportedName: "run",
		},
	}))
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: caller.FilePath, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageTypeScript, IsResolved: false}, Kind: basetypes.EdgeCalls, Line: 3})
	require.NoError(t, store.AddEdgeContext(context.Background(), call))
	persistResolverTestImport(t, store, resolverTestImport{filePath: caller.FilePath, language: basetypes.LanguageTypeScript, importPath: "./index", localName: "run", importedName: "run", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	ctx := mustBuildResolverContext(t, context.Background(), store)
	require.True(t, mustResolveEdge(t, New(store), ctx, call))
	require.Equal(t, wanted.ID, call.To)
}
func TestResolveLocalImportAliasThroughWildcardReExport(t *testing.T) {
	ctx := context.Background()
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/main.ts", Language: basetypes.LanguageTypeScript}
	barrel := &basetypes.Node{ID: "barrel-file", Kind: basetypes.KindFile, Name: "index.ts", FilePath: "app/index.ts", Language: basetypes.LanguageTypeScript}
	targetFile := &basetypes.Node{ID: "target-file", Kind: basetypes.KindFile, Name: "service.ts", FilePath: "app/service.ts", Language: basetypes.LanguageTypeScript}
	wanted := &basetypes.Node{ID: "service-run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app/service.ts", Language: basetypes.LanguageTypeScript}
	for _, node := range []*basetypes.Node{caller, barrel, targetFile, wanted} {
		require.NoError(t, store.AddNodeContext(ctx, node))
	}
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: caller.ID, To: barrel.ID, Kind: basetypes.EdgeImports, SourceFile: caller.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{basetypes.MetaImportPath: "./index", basetypes.MetaImportedName: "run"}}))
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: barrel.ID, To: basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "./service", Name: "*", Language: basetypes.LanguageTypeScript}.ToNodeID(), Kind: basetypes.EdgeReExports, SourceFile: barrel.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "*", Meta: map[string]any{basetypes.MetaImportPath: "./service", basetypes.MetaImportedName: "*"}}))
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: caller.FilePath, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageTypeScript}, Kind: basetypes.EdgeCalls, Line: 3})
	require.NoError(t, store.AddEdgeContext(ctx, call))
	persistResolverTestImport(t, store, resolverTestImport{filePath: caller.FilePath, language: basetypes.LanguageTypeScript, importPath: "./index", localName: "run", importedName: "run", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	resolver := New(store)
	resolverContext := mustBuildResolverContext(t, ctx, store)
	require.True(t, mustResolveEdge(t, resolver, resolverContext, call))
	require.Equal(t, wanted.ID, call.To)
}
func TestResolveLocalImportAliasThroughAmbiguousReExport(t *testing.T) {
	ctx := context.Background()
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/main.ts", Language: basetypes.LanguageTypeScript}
	barrel := &basetypes.Node{ID: "barrel-file", Kind: basetypes.KindFile, Name: "index.ts", FilePath: "app/index.ts", Language: basetypes.LanguageTypeScript}
	serviceTS := &basetypes.Node{ID: "service-ts", Kind: basetypes.KindFile, Name: "service.ts", FilePath: "app/service.ts", Language: basetypes.LanguageTypeScript}
	serviceJS := &basetypes.Node{ID: "service-js", Kind: basetypes.KindFile, Name: "service.js", FilePath: "app/service.js", Language: basetypes.LanguageJavaScript}
	for _, node := range []*basetypes.Node{caller, barrel, serviceTS, serviceJS} {
		require.NoError(t, store.AddNodeContext(ctx, node))
	}
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{
		From: caller.ID, To: barrel.ID, Kind: basetypes.EdgeImports, SourceFile: caller.FilePath,
		TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{
			basetypes.MetaImportedName: "run", basetypes.MetaImportPath: "./index",
		},
	}))
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{
		From: barrel.ID,
		To:   basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: "./service", Name: "run", Language: basetypes.LanguageTypeScript}.ToNodeID(),
		Kind: basetypes.EdgeReExports, SourceFile: barrel.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run",
		Meta: map[string]any{basetypes.MetaImportPath: "./service", basetypes.MetaImportedName: "run"},
	}))
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: caller.FilePath, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageTypeScript}, Kind: basetypes.EdgeCalls, Line: 3})
	require.NoError(t, store.AddEdgeContext(ctx, call))
	persistResolverTestImport(t, store, resolverTestImport{filePath: caller.FilePath, language: basetypes.LanguageTypeScript, importPath: "./index", localName: "run", importedName: "run", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	resolver := New(store)
	resolverContext := mustBuildResolverContext(t, ctx, store)
	require.False(t, mustResolveEdge(t, resolver, resolverContext, call), "ambiguous exact module extensions must remain unresolved")
	require.NotEqual(t, serviceTS.ID, call.To)
	require.NotEqual(t, serviceJS.ID, call.To)
}
func TestResolveLocalImportAliasThroughCyclicReExport(t *testing.T) {
	ctx := context.Background()
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/main.ts", Language: basetypes.LanguageTypeScript}
	first := &basetypes.Node{ID: "first", Kind: basetypes.KindFile, Name: "first.ts", FilePath: "app/first.ts", Language: basetypes.LanguageTypeScript}
	second := &basetypes.Node{ID: "second", Kind: basetypes.KindFile, Name: "second.ts", FilePath: "app/second.ts", Language: basetypes.LanguageTypeScript}
	for _, node := range []*basetypes.Node{caller, first, second} {
		require.NoError(t, store.AddNodeContext(ctx, node))
	}
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: caller.ID, To: first.ID, Kind: basetypes.EdgeImports, SourceFile: caller.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{basetypes.MetaImportPath: "./first", basetypes.MetaImportedName: "run"}}))
	addReExport := func(from, importPath string) {
		t.Helper()
		require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{
			From: from, To: basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: importPath, Name: "run", Language: basetypes.LanguageTypeScript}.ToNodeID(),
			Kind: basetypes.EdgeReExports, SourceFile: map[string]string{first.ID: first.FilePath, second.ID: second.FilePath}[from], TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run",
			Meta: map[string]any{basetypes.MetaImportPath: importPath, basetypes.MetaImportedName: "run"},
		}))
	}
	addReExport(first.ID, "./second")
	addReExport(second.ID, "./first")
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: caller.FilePath, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageTypeScript}, Kind: basetypes.EdgeCalls, Line: 3})
	require.NoError(t, store.AddEdgeContext(ctx, call))
	persistResolverTestImport(t, store, resolverTestImport{filePath: caller.FilePath, language: basetypes.LanguageTypeScript, importPath: "./index", localName: "run", importedName: "run", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	resolver := New(store)
	resolverContext := mustBuildResolverContext(t, ctx, store)
	require.False(t, mustResolveEdge(t, resolver, resolverContext, call), "cyclic re-export must remain unresolved")
}
func TestResolveLocalImportAliasThroughAmbiguousReExportSources(t *testing.T) {
	ctx := context.Background()
	store := graph_memory.New()
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindFunction, Name: "main", FilePath: "app/main.ts", Language: basetypes.LanguageTypeScript}
	barrel := &basetypes.Node{ID: "barrel", Kind: basetypes.KindFile, Name: "index.ts", FilePath: "app/index.ts", Language: basetypes.LanguageTypeScript}
	aFile := &basetypes.Node{ID: "a-file", Kind: basetypes.KindFile, Name: "a.ts", FilePath: "app/a.ts", Language: basetypes.LanguageTypeScript}
	bFile := &basetypes.Node{ID: "b-file", Kind: basetypes.KindFile, Name: "b.ts", FilePath: "app/b.ts", Language: basetypes.LanguageTypeScript}
	aRun := &basetypes.Node{ID: "a-run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app/a.ts", Language: basetypes.LanguageTypeScript}
	bRun := &basetypes.Node{ID: "b-run", Kind: basetypes.KindFunction, Name: "run", FilePath: "app/b.ts", Language: basetypes.LanguageTypeScript}
	for _, node := range []*basetypes.Node{caller, barrel, aFile, bFile, aRun, bRun} {
		require.NoError(t, store.AddNodeContext(ctx, node))
	}
	require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: caller.ID, To: barrel.ID, Kind: basetypes.EdgeImports, SourceFile: caller.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{basetypes.MetaImportPath: "./index", basetypes.MetaImportedName: "run"}}))
	add := func(importPath string) {
		require.NoError(t, store.AddEdgeContext(ctx, &basetypes.Edge{From: barrel.ID, To: basetypes.ToNode{NodeKind: basetypes.KindImport, PkgName: importPath, Name: "run", Language: basetypes.LanguageTypeScript}.ToNodeID(), Kind: basetypes.EdgeReExports, SourceFile: barrel.FilePath, TargetModuleClass: basetypes.ModuleLocalProject, ResolutionState: basetypes.ResolutionResolved, Alias: "run", Meta: map[string]any{basetypes.MetaImportPath: importPath, basetypes.MetaImportedName: "run"}}))
	}
	add("./a")
	add("./b")
	call := tsemitter.NewNodeEmitter(tsemitter.NodeEmitterConfig{Root: nil, FilePath: caller.FilePath, FileID: "", Language: "", Result: nil}).Edge(tsemitter.EdgeSpec{From: caller.ID, To: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "run", Language: basetypes.LanguageTypeScript}, Kind: basetypes.EdgeCalls, Line: 3})
	require.NoError(t, store.AddEdgeContext(ctx, call))
	persistResolverTestImport(t, store, resolverTestImport{filePath: caller.FilePath, language: basetypes.LanguageTypeScript, importPath: "./index", localName: "run", importedName: "run", bindingKind: basetypes.ImportBindingKindNamed, moduleClass: basetypes.ModuleLocalProject})
	resolver := New(store)
	resolverContext := mustBuildResolverContext(t, ctx, store)
	require.False(t, mustResolveEdge(t, resolver, resolverContext, call), "multiple exact re-export sources must remain unresolved")
	require.NotEqual(t, aRun.ID, call.To)
	require.NotEqual(t, bRun.ID, call.To)
}

// TestUniqueImportPathCandidate verifies exact directory matching and ambiguity rejection rules.
func TestUniqueImportPathCandidate(t *testing.T) {
	exact := &basetypes.Node{ID: "exact", Kind: basetypes.KindFunction, FilePath: "src/alpha/Worker.kt"}
	baseAlpha := &basetypes.Node{ID: "base-alpha", Kind: basetypes.KindFunction, FilePath: "alpha/Service.kt"}
	baseBeta := &basetypes.Node{ID: "base-beta", Kind: basetypes.KindFunction, FilePath: "beta/Service.kt"}
	partial := &basetypes.Node{ID: "partial", Kind: basetypes.KindFunction, FilePath: "src/notalpha/Worker.kt"}
	tests := []struct {
		name       string
		candidates []*basetypes.Node
		importPath string
		wantID     string
	}{
		{name: "exact directory", candidates: []*basetypes.Node{partial, exact}, importPath: "alpha", wantID: exact.ID},
		{name: "exact module file", candidates: []*basetypes.Node{baseAlpha}, importPath: "alpha/Service", wantID: baseAlpha.ID},
		{name: "basename fallback rejected", candidates: []*basetypes.Node{baseAlpha}, importPath: "Service"},
		{name: "ambiguous basename", candidates: []*basetypes.Node{baseAlpha, baseBeta}, importPath: "Service"},
		{name: "partial directory rejected", candidates: []*basetypes.Node{partial}, importPath: "alpha"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := uniqueImportPathCandidate(test.candidates, test.importPath)
			if test.wantID == "" {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.Equal(t, test.wantID, got.ID)
		})
	}
}
