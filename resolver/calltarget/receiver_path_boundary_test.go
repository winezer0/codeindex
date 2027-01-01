package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestGoFieldCandidateKeepsGraphIdentity rejects homonyms outside the caller's graph scope.
func TestGoFieldCandidateKeepsGraphIdentity(t *testing.T) {
	for _, dimension := range []string{"workspace", "repo", "project", "language"} {
		t.Run(dimension, func(t *testing.T) {
			store := newTestStore()
			caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
			root := builtinBoundaryNode(t, "root", "source.go", basetypes.LanguageGo, basetypes.KindLocal)
			field := builtinBoundaryNode(t, "Field", "other.go", basetypes.LanguageGo, basetypes.KindField)
			field.PkgName, field.TypeName = "p", "Root"
			field.Meta = map[string]any{basetypes.MetaFieldType: "Leaf"}
			switch dimension {
			case "workspace":
				field.WorkspaceID = "other"
			case "repo":
				field.RepoPrefix = "other"
			case "project":
				field.ProjectID = "other"
			case "language":
				field.Language = basetypes.LanguageJava
			}
			var err error
			field.ScopeID, err = scope.BuildScopeID(field.WorkspaceID, field.RepoPrefix, field.ProjectID)
			require.NoError(t, err)
			field.InitNodeID()
			typeRef := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Root", PkgName: "p"}
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, root, field}, []*basetypes.Edge{
				{From: root.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf},
				nativeTargetEdge(&basetypes.Edge{From: root.ID, Kind: basetypes.EdgeTypedAs}, typeRef),
			}))
			ctx := mustBuildResolverContext(t, t.Context(), store)
			edge := nativeTargetEdge(&basetypes.Edge{From: caller.ID, Kind: basetypes.EdgeReads, SourceFile: caller.FilePath, Meta: map[string]any{basetypes.MetaReceiverPath: "root"}}, (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Field"}))
			require.Nil(t, New(store).goFieldCandidate(ctx, edge))
			own := builtinBoundaryNode(t, "Field", "own.go", basetypes.LanguageGo, basetypes.KindField)
			own.PkgName, own.TypeName = "p", "Root"
			own.InitNodeID()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{own}, nil))
			ctx = mustBuildResolverContext(t, t.Context(), store)
			require.Equal(t, own.ID, New(store).goFieldCandidate(ctx, edge).ID)
		})
	}
}

// TestReceiverTypeEvidenceRejectsAmbiguity prevents candidate or conflicting types from becoming exact fields.
func TestReceiverTypeEvidenceRejectsAmbiguity(t *testing.T) {
	for _, scenario := range []string{"candidate", "conflict", "candidate value", "conflicting returns"} {
		t.Run(scenario, func(t *testing.T) {
			store := newTestStore()
			root := builtinBoundaryNode(t, "root", "source.go", basetypes.LanguageGo, basetypes.KindLocal)
			first := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "First", PkgName: "p"}.InitToNodeID()
			second := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Second", PkgName: "p"}.InitToNodeID()
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{root.ID: root}, outEdgesByNode: map[string][]*basetypes.Edge{}, inEdgesByNode: map[string][]*basetypes.Edge{}}
			switch scenario {
			case "candidate":
				ctx.outEdgesByNode[root.ID] = []*basetypes.Edge{{Kind: basetypes.EdgeTypeCandidate, To: first}}
			case "conflict":
				ctx.outEdgesByNode[root.ID] = []*basetypes.Edge{{Kind: basetypes.EdgeTypedAs, To: first}, {Kind: basetypes.EdgeTypedAs, To: second}}
			case "candidate value":
				ctx.outEdgesByNode[root.ID] = []*basetypes.Edge{{Kind: basetypes.EdgeTypedAs, To: first, Meta: map[string]any{basetypes.MetaCandidate: true}}}
			case "conflicting returns":
				for _, name := range []string{"First", "Second"} {
					factory := builtinBoundaryNode(t, name, "source.go", basetypes.LanguageGo, basetypes.KindFunction)
					factory.PkgName = "p"
					factory.Meta = map[string]any{basetypes.MetaReturnType: name}
					factory.InitNodeID()
					ctx.nodeByID[factory.ID] = factory
					ctx.inEdgesByNode[root.ID] = append(ctx.inEdgesByNode[root.ID], &basetypes.Edge{From: factory.ID, To: root.ID, Kind: basetypes.EdgeReturnsTo})
				}
			}
			resolver := New(store)
			require.Empty(t, resolver.receiverNodeType(ctx, root, map[string]bool{}))
			// Reverse graph insertion order: ambiguous facts must never pick a different winner.
			for _, edges := range [][]*basetypes.Edge{ctx.outEdgesByNode[root.ID], ctx.inEdgesByNode[root.ID]} {
				for i, j := 0, len(edges)-1; i < j; i, j = i+1, j-1 {
					edges[i], edges[j] = edges[j], edges[i]
				}
			}
			require.Empty(t, resolver.receiverNodeType(ctx, root, map[string]bool{}))
		})
	}
}

// TestReceiverPathValueSources checks typed, forwarded, return-bound and cyclic roots.
func TestReceiverPathValueSources(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
	root := builtinBoundaryNode(t, "root", "source.go", basetypes.LanguageGo, basetypes.KindLocal)
	typed := builtinBoundaryNode(t, "typed", "source.go", basetypes.LanguageGo, basetypes.KindLocal)
	factory := builtinBoundaryNode(t, "factory", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
	factory.Meta = map[string]any{basetypes.MetaReturnType: "*Root"}
	factory.PkgName = "p"
	factory.InitNodeID()
	field := builtinBoundaryNode(t, "child", "source.go", basetypes.LanguageGo, basetypes.KindField)
	field.PkgName, field.TypeName = "p", "Root"
	field.Meta = map[string]any{basetypes.MetaFieldType: "*Leaf"}
	field.InitNodeID()
	rootType := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Root", PkgName: "p"}
	edges := []*basetypes.Edge{
		{From: root.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf},
		nativeTargetEdge(&basetypes.Edge{From: typed.ID, Kind: basetypes.EdgeTypedAs}, rootType),
		{From: typed.ID, To: root.ID, Kind: basetypes.EdgeValueFlow},
	}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, root, typed, factory, field}, edges))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	resolver := New(store)
	call := &basetypes.Edge{From: caller.ID, SourceFile: caller.FilePath, Line: 5, SourceCol: 1, Meta: map[string]any{basetypes.MetaReceiverPath: "root.child"}}
	require.Equal(t, "p.Leaf", resolver.inferReceiverPathType(ctx, call))
	require.Equal(t, basetypes.ReceiverEvidenceTyped, call.Meta[basetypes.MetaReceiverEvidence])
	ctx.inEdgesByNode[root.ID] = []*basetypes.Edge{{From: factory.ID, To: root.ID, Kind: basetypes.EdgeReturnsTo}}
	require.Equal(t, "p.Root", resolver.receiverNodeType(ctx, root, map[string]bool{}))
	ctx.inEdgesByNode[root.ID][0].Meta = map[string]any{basetypes.MetaReturnPosition: 1}
	require.Empty(t, resolver.receiverNodeType(ctx, root, map[string]bool{}))
	ctx.inEdgesByNode[root.ID] = []*basetypes.Edge{{From: root.ID, To: root.ID, Kind: basetypes.EdgeValueFlow}}
	require.Empty(t, resolver.receiverNodeType(ctx, root, map[string]bool{}))
	require.Empty(t, resolver.inferReceiverPathType(nil, call))
	call.Meta[basetypes.MetaReceiverPath] = "missing.child"
	require.Empty(t, resolver.inferReceiverPathType(ctx, call))
	call.Meta[basetypes.MetaReceiverPath] = "root"
	require.Empty(t, resolver.inferReceiverPathType(ctx, call))
	call.Meta[basetypes.MetaImportPath] = "p.Root"
	require.Empty(t, resolver.receiverPathRootType(ctx, call, "root"), "target package metadata does not identify the receiver variable")
	require.Empty(t, resolver.receiverPathRootType(ctx, call, ""))
}

// TestReceiverPathImportedRoots checks aliases, persisted imports and package variables.
func TestReceiverPathImportedRoots(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "Caller", "source.go", basetypes.LanguageGo, basetypes.KindFunction)
	variable := builtinBoundaryNode(t, "Default", "source.go", basetypes.LanguageGo, basetypes.KindVariable)
	variable.PkgName = "p"
	variable.InitNodeID()
	typeRef := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Root", PkgName: "p"}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, variable}, []*basetypes.Edge{nativeTargetEdge(&basetypes.Edge{From: variable.ID, Kind: basetypes.EdgeTypedAs}, typeRef)}))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	edge := &basetypes.Edge{From: caller.ID, SourceFile: caller.FilePath}
	key := ctx.importBindingFileKeyForEdge(edge)
	ctx.importAliasesByFile[key] = map[string]importedSymbol{"alias": {importPath: "p"}}
	resolver := New(store)
	require.Equal(t, "p", resolver.receiverPathRootType(ctx, edge, "alias"))
	ctx.importAliasesByFile[key] = nil
	ctx.bindingsByFile[key] = []graph_store.ImportBinding{{LocalName: "alias", ImportPath: "p"}}
	require.Equal(t, "p", resolver.receiverPathRootType(ctx, edge, "alias"))
	require.Equal(t, "p.Root", resolver.receiverPathFieldType(ctx, "p", "Default"))
	require.Empty(t, resolver.receiverPathFieldType(ctx, "q", "Default"))
	require.Empty(t, resolver.receiverPathFieldType(ctx, "p.Root", "missing"))
}

// TestRustGenericReceiverFieldUsesDeclarationFileImport preserves exact module identity across field paths.
func TestRustGenericReceiverFieldUsesDeclarationFileImport(t *testing.T) {
	caller := &basetypes.Node{ID: "caller", Kind: basetypes.KindMethod, Name: "run", Language: basetypes.LanguageRust, ScopeID: "scope", FilePath: "error.rs"}
	owner := &basetypes.Node{ID: "owner", Kind: basetypes.KindType, Name: "Error", Language: basetypes.LanguageRust, ScopeID: "scope", PkgName: "src", TypeName: "Error"}
	field := &basetypes.Node{
		ID: "inner-field", Kind: basetypes.KindField, Name: "inner", Language: basetypes.LanguageRust,
		ScopeID: "scope", FilePath: "lib.rs", PkgName: "src", TypeName: "Error",
		Meta: map[string]any{basetypes.MetaReceiver: "Error", basetypes.MetaFieldType: "Own<ErrorImpl>"},
	}
	key := importBindingFileKey{scopeID: field.ScopeID, filePath: canonicalGraphPath(field.FilePath)}
	ctx := &ResolverContext{
		nodeByID: map[string]*basetypes.Node{caller.ID: caller, owner.ID: owner},
		outEdgesByNode: map[string][]*basetypes.Edge{
			caller.ID: {{From: caller.ID, To: owner.ID, Kind: basetypes.EdgeMemberOf}},
		},
		nodesByName: map[string][]*basetypes.Node{"inner": {field}},
		importAliasesByFile: map[importBindingFileKey]map[string]importedSymbol{
			key: {"Own": {importPath: "crate::ptr", name: "Own"}},
		},
	}
	edge := nativeTargetEdge(&basetypes.Edge{
		From: caller.ID,
		Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Meta: map[string]any{basetypes.MetaRustRecv: "self.inner"},
	}, (basetypes.ToNode{Language: basetypes.LanguageRust, NodeKind: basetypes.KindMethod, Name: "by_mut"}))

	resolver := New(newTestStore())
	require.Equal(t, basetypes.LanguageRust, edgeLanguage(edge))
	require.Equal(t, []string{"self", "inner"}, splitReceiverPath(edge.Meta[basetypes.MetaRustRecv]))
	require.Same(t, field, receiverPathFieldCandidate(ctx, edge, "src", "Error", "inner"))
	require.Equal(t, "crate::ptr::Own<ErrorImpl>", qualifyRustReceiverFieldImport(ctx, field, "Own<ErrorImpl>"))
	require.Equal(t, "Error", resolver.memberOwnerType(ctx, caller.ID))
	require.Equal(t, "src.Error", rustMemberOwnerType(ctx, edge))
	require.Equal(t, "crate::ptr::Own<ErrorImpl>", resolver.receiverPathFieldTypeForEdge(ctx, edge, "src.Error", "inner"))
	got := resolver.inferReceiverPathType(ctx, edge)
	require.Equal(t, "crate::ptr::Own<ErrorImpl>", got)
	require.Equal(t, basetypes.ReceiverEvidenceTyped, edge.Meta[basetypes.MetaReceiverEvidence])
}

// TestRustSelfReceiverPathUsesScopedLexicalType resolves self fields without requiring a member edge.
func TestRustSelfReceiverPathUsesScopedLexicalType(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "run", "error.rs", basetypes.LanguageRust, basetypes.KindMethod)
	caller.PkgName = "src"
	caller.InitNodeID()
	field := builtinBoundaryNode(t, "inner", "lib.rs", basetypes.LanguageRust, basetypes.KindField)
	field.PkgName, field.TypeName = "src", "Error"
	field.Meta = map[string]any{basetypes.MetaReceiver: "Error", basetypes.MetaFieldType: "Own<ErrorImpl>"}
	field.InitNodeID()
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, field}, nil))
	at := basetypes.LexicalPosition{Line: 2, Column: 5}
	addLexicalFile(t, store, caller, []basetypes.LexicalBindingFact{
		{Name: "self", Kind: basetypes.LexicalParameter, TypeName: "Self", Declaration: at, VisibleFrom: at, InitializedAt: &at, Stable: true, Ordered: true},
		{Name: "Self", Namespace: basetypes.LexicalNamespaceType, Kind: basetypes.LexicalType, TypeName: "Error", VisibleFrom: at, InitializedAt: &at, Stable: true, Implicit: true},
	})
	ctx := mustBuildResolverContext(t, t.Context(), store)
	key := importBindingFileKey{scopeID: field.ScopeID, filePath: canonicalGraphPath(field.FilePath)}
	ctx.importAliasesByFile[key] = map[string]importedSymbol{"Own": {importPath: "crate::ptr", name: "Own"}}
	edge := nativeTargetEdge(&basetypes.Edge{
		From: caller.ID,
		Kind: basetypes.EdgeCalls, SourceFile: caller.FilePath, Line: 3, SourceCol: 1,
		Meta: map[string]any{basetypes.MetaRustRecv: "self.inner", basetypes.MetaLexicalName: "self"},
	}, (basetypes.ToNode{Language: basetypes.LanguageRust, NodeKind: basetypes.KindMethod, Name: "by_mut"}))

	require.Equal(t, "src.Error", rustMemberOwnerType(ctx, edge))
	require.Equal(t, "crate::ptr::Own<ErrorImpl>", New(store).inferReceiverPathType(ctx, edge))
}

// TestGoFieldResolutionUsesExactReturnAndImportIdentity follows a constructor result into its declared field type.
func TestGoFieldResolutionUsesExactReturnAndImportIdentity(t *testing.T) {
	store := newTestStore()
	caller := builtinBoundaryNode(t, "main", "main.go", basetypes.LanguageGo, basetypes.KindFunction)
	caller.PkgName = "main"
	caller.InitNodeID()
	local := builtinBoundaryNode(t, "server", "main.go", basetypes.LanguageGo, basetypes.KindLocal)
	local.PkgName = "main"
	local.InitNodeID()
	constructor := builtinBoundaryNode(t, "NewServer", "core/server.go", basetypes.LanguageGo, basetypes.KindFunction)
	constructor.PkgName = "core"
	constructor.Meta = map[string]any{basetypes.MetaReturnType: "Server"}
	constructor.InitNodeID()
	field := builtinBoundaryNode(t, "Server", "core/server.go", basetypes.LanguageGo, basetypes.KindField)
	field.PkgName, field.TypeName = "core", "Server"
	field.Meta = map[string]any{basetypes.MetaReceiver: "Server", basetypes.MetaFieldType: "*http.Server"}
	field.InitNodeID()
	edges := []*basetypes.Edge{
		{From: local.ID, To: caller.ID, Kind: basetypes.EdgeMemberOf},
		{From: constructor.ID, To: local.ID, Kind: basetypes.EdgeReturnsTo, Meta: map[string]any{basetypes.MetaReturnPosition: 0}},
	}
	require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{caller, local, constructor, field}, edges))
	ctx := mustBuildResolverContext(t, t.Context(), store)
	ctx.importAliasesByFile[importBindingFileKey{scopeID: field.ScopeID, filePath: field.FilePath}] = map[string]importedSymbol{"http": {importPath: "net/http"}}
	resolver := New(store)
	read := nativeTargetEdge(&basetypes.Edge{
		From: caller.ID,
		Kind: basetypes.EdgeReads, SourceFile: caller.FilePath, Line: 5,
		Meta: map[string]any{basetypes.MetaReceiverPath: "server", basetypes.MetaReceiverType: "Server"},
	}, (basetypes.ToNode{NodeKind: basetypes.KindField, Name: "Server", PkgName: "main", Language: basetypes.LanguageGo}))
	require.Equal(t, field.ID, resolver.goFieldCandidate(ctx, read).ID)
	call := &basetypes.Edge{From: caller.ID, SourceFile: caller.FilePath, Line: 5, Meta: map[string]any{basetypes.MetaReceiverPath: "server.Server"}}
	require.Equal(t, "net/http.Server", resolver.inferReceiverPathType(ctx, call))
}

// TestReceiverPathNormalization checks source forms without guessing container element types.
func TestReceiverPathNormalization(t *testing.T) {
	for _, tc := range []struct{ raw, pkg, want string }{
		{"*Leaf", "p", "p.Leaf"}, {"q.Leaf", "p", "q.Leaf"}, {"Leaf", "", "Leaf"},
		{"[]Leaf", "p", ""}, {"map[string]Leaf", "p", ""}, {"", "p", ""},
	} {
		t.Run(tc.raw+tc.pkg, func(t *testing.T) {
			require.Equal(t, tc.want, qualifiedReceiverFieldType(tc.raw, tc.pkg))
		})
	}
	require.Equal(t, []string{"root", "leaf"}, splitReceiverPath(" root . .bad() . leaf "))
	require.Empty(t, splitReceiverPath(nil))
	require.Equal(t, "p.T", qualifiedReceiverType("p", "", "*T"))
	require.Empty(t, qualifiedReceiverType("p", "", ""))
	for _, tc := range []struct{ raw, pkg, name string }{
		{"example.org/p.T", "example.org/p", "T"}, {"example.org/p", "example.org/p", ""}, {"T", "", "T"},
	} {
		pkg, name := splitReceiverType(tc.raw)
		require.Equal(t, []string{tc.pkg, tc.name}, []string{pkg, name})
	}
	for _, value := range []any{int(2), int64(2), float64(2)} {
		require.Equal(t, 2, edgeReturnPosition(&basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: value}}))
	}
	require.Zero(t, edgeReturnPosition(nil))
	require.Zero(t, edgeReturnPosition(&basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: "2"}}))
	require.True(t, sameReceiverPackage("p", "example/p", "T"))
	require.False(t, sameReceiverPackage("q", "example/p", "T"))
}

// TestReceiverDeclaredReturnsPreservePackageAndSlot rejects contradictory declarations instead of guessing from a short name.
func TestReceiverDeclaredReturnsPreservePackageAndSlot(t *testing.T) {
	factory := &basetypes.Node{ID: basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "Factory", PkgName: "owner", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID(), Meta: map[string]any{basetypes.MetaReturnType: "Wrong"}}
	store := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Store", PkgName: "facts", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	other := basetypes.ToNode{NodeKind: basetypes.KindType, Name: "Other", PkgName: "facts", Language: basetypes.LanguageGo, IsResolved: true}.InitToNodeID()
	for _, tc := range []struct {
		name    string
		slot    int
		targets []string
		want    string
		found   bool
	}{
		{"cross package", 0, []string{store}, "facts.Store", true},
		{"second result", 1, []string{other}, "facts.Other", true},
		{"ambiguous result", 0, []string{store, other}, "", true},
		{"no declaration", 0, nil, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &ResolverContext{nodeByID: map[string]*basetypes.Node{}, outEdgesByNode: map[string][]*basetypes.Edge{}}
			for _, target := range tc.targets {
				ctx.outEdgesByNode[factory.ID] = append(ctx.outEdgesByNode[factory.ID], &basetypes.Edge{Kind: basetypes.EdgeReturns, To: target, Meta: map[string]any{basetypes.MetaReturnPosition: tc.slot}})
			}
			typed, found := receiverDeclaredReturnType(ctx, factory, &basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: tc.slot}})
			require.Equal(t, tc.want, typed)
			require.Equal(t, tc.found, found)
		})
	}
}
