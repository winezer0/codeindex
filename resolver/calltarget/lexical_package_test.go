package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/lexical"
)

// TestKotlinInvisibleSourceRestoresBareCatalogLookup removes stale source qualification.
func TestKotlinInvisibleSourceRestoresBareCatalogLookup(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	sibling := builtinBoundaryNode(t, "println", "caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	sibling.StartLine, sibling.StartCol = 20, 5
	sibling.InitNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, sibling}, nil))
	addLexicalFile(t, store, caller, nil)
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, To: sibling.ID, Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 5, Origin: basetypes.OriginASTResolved}
	require.True(t, invalidateLexicalSourceTarget(ctx, edge))
	target := edge.TargetIdentity()
	want := basetypes.ToNode{Name: "println", NodeKind: basetypes.KindFunction, Language: basetypes.LanguageKotlin}
	require.True(t, target.SameNodeIdentity(want))
	require.Equal(t, want.NativeNodeID(), target.ID)
}

// packageTestIndex builds explicit isolated package, import and function environments.
func packageTestIndex(t *testing.T, bindings []basetypes.LexicalBindingFact, wildcard ...bool) *lexical.Index {
	t.Helper()
	start := basetypes.LexicalPosition{Line: 1, Column: 1}
	end := basetypes.LexicalPosition{Line: 100, Column: 1}
	b := lexical.NewBuilder(start, end)
	if len(wildcard) != 0 && wildcard[0] {
		b.Snapshot.Scopes[0].Dynamic = true
	}
	b.AddScope(1, basetypes.LexicalPackage, start, end)
	b.AddScope(2, basetypes.LexicalBlock, start, end)
	b.AddScope(3, basetypes.LexicalFunction, basetypes.LexicalPosition{Line: 40, Column: 1}, basetypes.LexicalPosition{Line: 80, Column: 1})
	b.Snapshot.Bindings = bindings
	index, err := lexical.New(b.Snapshot)
	require.NoError(t, err)
	return index
}

// TestKotlinPackagePrecedesWildcardImports preserves package priority without bypassing receiver barriers.
func TestKotlinPackagePrecedesWildcardImports(t *testing.T) {
	caller := builtinBoundaryNode(t, "Caller", "src/first/Caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	source := builtinBoundaryNode(t, "run", "src/second/Local.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	source.PkgName = caller.PkgName
	source.StartLine, source.StartCol, source.EndLine, source.EndCol = 10, 1, 10, 50
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, lexical: &lexicalContext{files: make(map[importBindingFileKey]*lexical.Index), packages: make(map[lexicalPackageKey]*lexicalPackage)}}
	index := packageTestIndex(t, nil, true)
	ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}] = index
	ctx.addLexicalPackageFile(caller, index)
	ctx.addLexicalPackageFile(source, packageTestIndex(t, []basetypes.LexicalBindingFact{packageTestBinding()}))
	call := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "run", Language: basetypes.LanguageKotlin, NodeKind: basetypes.KindFunction}).InitToNodeID(), SourceFile: caller.FilePath, Line: 50, SourceCol: 1, Kind: basetypes.EdgeCalls}
	selected := lexicalLookup(ctx, call, "run")
	require.Equal(t, basetypes.LexicalBound, selected.State)
	require.Equal(t, basetypes.LexicalFunction, selected.Binding.Kind)
	applicable, visible := kotlinPackageCandidate(ctx, call, source, selected)
	require.True(t, applicable)
	require.True(t, visible)
	missing := lexicalLookup(ctx, call, "println")
	require.Equal(t, basetypes.LexicalUnknown, missing.State)
	require.Equal(t, basetypes.LexicalFile, missing.BoundaryKind)
}

// packageTestBinding creates a stable source function slot with optional overload identities.
func packageTestBinding() basetypes.LexicalBindingFact {
	start := basetypes.LexicalPosition{Line: 1, Column: 1}
	return basetypes.LexicalBindingFact{Name: "run", ScopeID: 2, Kind: basetypes.LexicalFunction, Declaration: basetypes.LexicalPosition{Line: 10, Column: 5}, VisibleFrom: start, InitializedAt: &start, Stable: true, AdditionalDeclarations: []basetypes.LexicalPosition{{Line: 20, Column: 5}}}
}

// TestPackageIdentitySeparatesLanguagesScopesAndKotlinDirectories checks aggregation boundaries.
func TestPackageIdentitySeparatesLanguagesScopesAndKotlinDirectories(t *testing.T) {
	first := lexicalPackageIdentity("scope", "src/first/Caller.kt", "demo", basetypes.LanguageKotlin)
	require.Equal(t, first, lexicalPackageIdentity("scope", "src/second/Local.kt", "demo", basetypes.LanguageKotlin))
	for _, key := range []lexicalPackageKey{
		lexicalPackageIdentity("other", "src/first/Caller.kt", "demo", basetypes.LanguageKotlin),
		lexicalPackageIdentity("scope", "src/first/Caller.kt", "other", basetypes.LanguageKotlin),
		lexicalPackageIdentity("scope", "src/first/Caller.kt", "demo", basetypes.LanguageGo),
	} {
		require.NotEqual(t, first, key)
	}
	require.NotEqual(t, lexicalPackageIdentity("scope", "first/a.go", "demo", basetypes.LanguageGo), lexicalPackageIdentity("scope", "second/b.go", "demo", basetypes.LanguageGo))
}

// TestKotlinPackageOverloadsUseExactSourceIdentities rejects local and foreign-package candidates.
func TestKotlinPackageOverloadsUseExactSourceIdentities(t *testing.T) {
	caller := builtinBoundaryNode(t, "Caller", "src/first/Caller.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	source := builtinBoundaryNode(t, "run", "src/second/Local.kt", basetypes.LanguageKotlin, basetypes.KindFunction)
	source.PkgName = caller.PkgName
	source.StartLine, source.StartCol, source.EndLine, source.EndCol = 10, 1, 10, 50
	ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{caller.ID: caller}, lexical: &lexicalContext{files: make(map[importBindingFileKey]*lexical.Index), packages: make(map[lexicalPackageKey]*lexicalPackage)}}
	callerIndex := packageTestIndex(t, nil)
	ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}] = callerIndex
	ctx.addLexicalPackageFile(caller, callerIndex)
	ctx.addLexicalPackageFile(source, packageTestIndex(t, []basetypes.LexicalBindingFact{packageTestBinding()}))
	call := &basetypes.Edge{From: caller.ID, To: (basetypes.ToNode{Name: "run", Language: basetypes.LanguageKotlin, NodeKind: basetypes.KindFunction}).InitToNodeID(), SourceFile: caller.FilePath, Line: 50, SourceCol: 1, Kind: basetypes.EdgeCalls}
	selected := lexicalLookup(ctx, call, "run")
	require.Equal(t, basetypes.LexicalBound, selected.State)
	require.Equal(t, basetypes.LexicalFunction, selected.Binding.Kind)
	for _, tc := range []struct {
		name    string
		line    int
		foreign bool
		visible bool
	}{
		{"first overload", 10, false, true},
		{"second overload", 20, false, true},
		{"unrecorded declaration", 30, false, false},
		{"foreign analysis scope", 10, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			node := *source
			node.StartLine, node.EndLine = tc.line, tc.line
			if tc.foreign {
				node.ScopeID = "other"
			}
			applicable, visible := kotlinPackageCandidate(ctx, call, &node, selected)
			require.True(t, applicable)
			require.Equal(t, tc.visible, visible)
		})
	}
	local := packageTestBinding()
	local.ScopeID = 4
	local.Declaration, local.VisibleFrom = basetypes.LexicalPosition{Line: 42, Column: 5}, basetypes.LexicalPosition{Line: 42, Column: 8}
	local.InitializedAt = &local.VisibleFrom
	ctx.lexical.files[importBindingFileKey{scopeID: caller.ScopeID, filePath: canonicalGraphPath(caller.FilePath)}] = packageTestIndex(t, []basetypes.LexicalBindingFact{local})
	applicable, visible := kotlinPackageCandidate(ctx, call, source, lexicalLookup(ctx, call, "run"))
	require.False(t, applicable)
	require.False(t, visible)
}
