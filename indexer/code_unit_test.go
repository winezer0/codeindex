package indexer

import (
	stdctx "context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/indexer/internal/identity"
	"github.com/winezer0/codeindex/indexer/internal/importgraph"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// TestApplyCodeUnitIdentitySeparatesPackageNameFromDirectory verifies Go package display names do not define unit identity.
func TestApplyCodeUnitIdentitySeparatesPackageNameFromDirectory(t *testing.T) {
	first := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "internal/auth/a.go", PkgName: "auth", ScopeID: "scope", ProjectID: "."}
	second := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "internal/auth/b.go", PkgName: "renamed", ScopeID: "scope", ProjectID: "."}
	identity.ApplyCodeUnitIdentity(first)
	identity.ApplyCodeUnitIdentity(second)
	require.Equal(t, first.UnitID, second.UnitID)
	require.Equal(t, basetypes.CodeUnitKindPackage, first.UnitKind)
}

func TestApplyCodeUnitIdentitySeparatesCargoTargets(t *testing.T) {
	makeNode := func(filePath, crateName, targetID string) *basetypes.Node {
		return &basetypes.Node{
			Language: basetypes.LanguageRust, FilePath: filePath, PkgName: crateName, ScopeID: "scope", ProjectID: "project",
			AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeCrate}}, AccessScopeState: basetypes.AccessScopeStateParsed,
			Meta: map[string]any{
				basetypes.MetaModuleName: "sample-app", basetypes.MetaRustCrateName: crateName,
				basetypes.MetaRustTargetID: targetID, basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved),
			},
		}
	}
	lib := makeNode("src/lib.rs", "sample_app", "lib\x00sample_app\x00src/lib.rs")
	bin := makeNode("src/main.rs", "sample_app", "bin\x00sample_app\x00src/main.rs")
	identity.ApplyCodeUnitIdentity(lib)
	identity.ApplyCodeUnitIdentity(bin)
	require.NotEqual(t, lib.UnitID, bin.UnitID)
	require.NotEqual(t, callable.AccessScopes(lib)[0].Identity, callable.AccessScopes(bin)[0].Identity)

	unknown := makeNode("src/shared.rs", "src", "")
	unknown.Meta[basetypes.MetaRustTargetState] = string(basetypes.RustCrateTargetAmbiguous)
	unknown.AccessScopeState = basetypes.AccessScopeStateParsed
	identity.ApplyCodeUnitIdentity(unknown)
	require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateIncomplete), unknown.AccessScopeState)
}

func TestIndexContextAppliesCanonicalScope(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "service/run.go", AccessScopeState: basetypes.AccessScopeStateParsed}
	context := testIndexContext(t, "project")
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	if node.WorkspaceID != "workspace" || node.RepoPrefix != "repo" || node.ProjectID != "project" || node.ScopeID != context.ScopeID {
		t.Fatalf("scope fields = %+v", node)
	}
	if node.UnitKind != basetypes.CodeUnitKindPackage || node.UnitID == "" {
		t.Fatalf("unit identity = kind %q id %q", node.UnitKind, node.UnitID)
	}
}

// TestIndexContextDoesNotInferDeclarationAccess verifies Indexer consumes parser facts without rebuilding language visibility.
func TestIndexContextDoesNotInferDeclarationAccess(t *testing.T) {
	node := &basetypes.Node{
		Language: basetypes.LanguageCSharp, FilePath: "service.cs",
		Meta:             map[string]any{basetypes.MetaVisibility: basetypes.VisibilityInternal},
		AccessScopeState: basetypes.AccessScopeStateParsed,
	}
	if err := testIndexContext(t, "project").ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	require.Empty(t, callable.AccessScopes(node))
	require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateComplete), node.AccessScopeState)
}

func TestIndexContextAppliesBuildIdentityProvider(t *testing.T) {
	node := parsedAccessNode(basetypes.LanguageCSharp, "service.cs", basetypes.AccessScopeAssembly)
	context := testIndexContext(t, "project")
	context.BuildIdentityProvider = buildidentity.ProviderFunc(func(_ stdctx.Context, request buildidentity.Request) (buildidentity.Identity, error) {
		assemblyID, err := buildidentity.BuildAssemblyID(request, "service")
		if err != nil {
			return buildidentity.Identity{}, err
		}
		return buildidentity.Identity{AssemblyID: assemblyID}, nil
	})
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	if got := node.Meta[basetypes.MetaAssemblyID]; got != "workspace::repo::project::assembly::service" {
		t.Fatalf("assembly identity = %v", got)
	}
	boundaries := callable.AccessScopes(node)
	if len(boundaries) != 1 || boundaries[0].Identity != "workspace::repo::project::assembly::service" || node.AccessScopeState != basetypes.AccessScopeStateComplete {
		t.Fatalf("materialized boundaries = %+v, state = %q", boundaries, node.AccessScopeState)
	}
}

func TestIndexContextKeepsMissingManifestIdentityIncomplete(t *testing.T) {
	node := parsedAccessNode(basetypes.LanguageKotlin, "src/main/kotlin/Service.kt", basetypes.AccessScopeCompilationModule)
	context := testIndexContext(t, "project")
	context.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(stdctx.Context, buildidentity.Request) (buildidentity.Resolution, error) {
		return buildidentity.Resolution{Status: buildidentity.ResolutionUnavailable, Message: "missing manifest"}, nil
	})
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	if node.AccessScopeState != basetypes.AccessScopeStateIncomplete || callable.AccessScopes(node)[0].Identity != "" {
		t.Fatalf("boundaries = %+v, state = %q", callable.AccessScopes(node), node.AccessScopeState)
	}
}

func TestIndexContextAppliesBuildIdentityFriends(t *testing.T) {
	node := parsedAccessNode(basetypes.LanguageCSharp, "service.cs", basetypes.AccessScopeAssembly)
	context := testIndexContext(t, "service")
	context.BuildIdentityProvider = buildidentity.ResolutionProviderFunc(func(_ stdctx.Context, request buildidentity.Request) (buildidentity.Resolution, error) {
		assemblyID, err := buildidentity.BuildAssemblyID(request, "Service")
		return buildidentity.Resolution{Identity: buildidentity.Identity{AssemblyID: assemblyID}, FriendAssemblyIDs: []string{"workspace::repo::tests::assembly::Tests"}, Status: buildidentity.ResolutionResolved}, err
	})
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	boundaries := callable.AccessScopes(node)
	require.Len(t, boundaries, 1)
	require.Equal(t, []basetypes.AccessGrant{{Identity: "workspace::repo::tests::assembly::Tests", Origin: basetypes.AccessGrantOriginDeclaration}}, boundaries[0].Grants)
}

func TestDefaultConfigIncludesManifestIdentityProvider(t *testing.T) {
	if DefaultConfig().BuildIdentityProvider == nil {
		t.Fatal("default config has no build identity provider")
	}
}

func TestIndexContextRejectsIncompleteIdentity(t *testing.T) {
	tests := []identity.IndexContext{{ScopeID: "scope"}, {ProjectID: "project"}}
	for _, context := range tests {
		if err := context.ApplyNode(&basetypes.Node{}); err == nil {
			t.Fatalf("context %+v was accepted", context)
		}
	}
	if err := testIndexContext(t, "project").ApplyNode(nil); err == nil {
		t.Fatal("nil node was accepted")
	}
}

// TestGoInternalAccessRoot verifies exact and nested internal path boundaries.
func TestGoInternalAccessRoot(t *testing.T) {
	tests := []struct {
		path, root string
		restricted bool
	}{
		{path: "service", restricted: false},
		{path: "internal/service", root: ".", restricted: true},
		{path: "app/internal/service", root: "app", restricted: true},
		{path: "app/internal/feature/internal/service", root: "app/internal/feature", restricted: true},
		{path: "app/internal_api/service", restricted: false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			root, restricted := identity.GoInternalAccessRoot(tt.path)
			require.Equal(t, tt.restricted, restricted)
			require.Equal(t, tt.root, root)
		})
	}
}

// TestApplyCodeUnitIdentityStampsGoInternalBoundary verifies persisted node metadata.
func TestApplyCodeUnitIdentityStampsGoInternalBoundary(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "app/internal/service/run.go", ScopeID: "scope", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo"}
	identity.ApplyCodeUnitIdentity(node)
	require.Equal(t, []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeDirectorySubtree, Root: "app", Identity: "workspace::repo::project", Origin: basetypes.AccessScopeOriginContainer}}, callable.AccessScopes(node))
	require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateComplete), node.AccessScopeState)
}

func TestApplyCodeUnitIdentityDoesNotProjectNamespaceToAssembly(t *testing.T) {
	node := parsedAccessNode(basetypes.LanguageCSharp, "service.cs", basetypes.AccessScopeAssembly)
	node.PkgName, node.ScopeID, node.ProjectID = "Acme.Service", "scope", "project"
	node.WorkspaceID, node.RepoPrefix = "workspace", "repo"
	identity.ApplyCodeUnitIdentity(node)
	boundaries := callable.AccessScopes(node)
	require.Len(t, boundaries, 1)
	require.Empty(t, boundaries[0].Identity)
	require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateIncomplete), node.AccessScopeState)
}

// TestApplyCodeUnitIdentityResolvesRustModuleBoundaries verifies restricted Rust visibility roots.
func TestApplyCodeUnitIdentityResolvesRustModuleBoundaries(t *testing.T) {
	tests := []struct{ name, marker, want string }{
		{name: "current", marker: basetypes.AccessRootCurrentModule, want: "src/api/service"},
		{name: "parent", marker: basetypes.AccessRootParentModule, want: "src/api"},
		{name: "crate path", marker: basetypes.AccessRootCratePrefix + "api", want: "src/api"},
		{name: "current path", marker: basetypes.AccessRootCurrentPrefix + "shared", want: "src/api/service/shared"},
		{name: "parent path", marker: basetypes.AccessRootParentPrefix + "shared", want: "src/api/shared"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{Language: basetypes.LanguageRust, FilePath: "src/api/service.rs", ScopeID: "scope", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo"}
			callable.AppendAccessScope(node, basetypes.AccessScopeFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: test.marker, Origin: basetypes.AccessScopeOriginDeclaration})
			identity.ApplyCodeUnitIdentity(node)
			require.Equal(t, []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeDirectorySubtree, Root: test.want, Identity: "workspace::repo::project", Origin: basetypes.AccessScopeOriginDeclaration}}, callable.AccessScopes(node))
		})
	}
}

// TestApplyFriendProjectAccessCanonicalizesConfiguredUnits verifies language-neutral friend grants.
func TestApplyFriendProjectAccessCanonicalizesConfiguredUnits(t *testing.T) {
	tests := []struct {
		name      string
		scope     basetypes.AccessScopeKind
		wantGrant bool
	}{
		{name: "project", scope: basetypes.AccessScopeProject, wantGrant: true},
		{name: "assembly", scope: basetypes.AccessScopeAssembly},
		{name: "compilation", scope: basetypes.AccessScopeCompilationModule},
		{name: "crate", scope: basetypes.AccessScopeCrate},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			idx := &Indexer{config: IndexConfig{FriendProjects: map[string][]string{"service": {"tests", "tests", ""}}}}
			node := &basetypes.Node{ProjectID: "service", WorkspaceID: "workspace", RepoPrefix: "repo", AccessScopes: []basetypes.AccessScopeFact{{Scope: test.scope, Origin: basetypes.AccessScopeOriginDeclaration}}}
			identity.ApplyFriendProjectAccess(node, idx.config.FriendProjects)
			if test.wantGrant {
				require.Equal(t, []basetypes.AccessGrant{{Identity: "workspace::repo::tests", Origin: basetypes.AccessGrantOriginConfiguration}}, callable.AccessScopes(node)[0].Grants)
			} else {
				require.Empty(t, callable.AccessScopes(node)[0].Grants)
			}
		})
	}
}

func testIndexContext(t *testing.T, projectID string) identity.IndexContext {
	t.Helper()
	scopeID, err := scope.BuildScopeID("workspace", "repo", projectID)
	require.NoError(t, err)
	return identity.IndexContext{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: projectID, ScopeID: scopeID}
}

// parsedAccessNode creates an explicit parser-boundary fixture for Indexer identity tests.
func parsedAccessNode(languageName, filePath string, scope basetypes.AccessScopeKind) *basetypes.Node {
	return &basetypes.Node{
		Language: languageName, FilePath: filePath,
		AccessScopes:     []basetypes.AccessScopeFact{{Scope: scope, Origin: basetypes.AccessScopeOriginDeclaration}},
		AccessScopeState: basetypes.AccessScopeStateParsed,
	}
}

// TestUniqueBindingTargetUnitUsesJavaNamespaceHint verifies class paths resolve to their namespace unit.
func TestUniqueBindingTargetUnitUsesJavaNamespaceHint(t *testing.T) {
	node := &basetypes.Node{Name: "List", Language: basetypes.LanguageJava, PkgName: "java.util", ScopeID: "scope", ProjectID: ".", UnitID: "java-util", UnitKind: basetypes.CodeUnitKindNamespace}
	binding := graph_store.ImportBinding{Language: basetypes.LanguageJava, ScopeID: "scope", ProjectID: ".", ImportPath: "java/util/List", ImportedName: "List", BindingKind: basetypes.ImportBindingKindNamed, UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindNamespace, LogicalPath: "java/util"}}
	require.Equal(t, "java-util", importgraph.UniqueBindingTargetUnit(binding, []*basetypes.Node{node}))
}

// TestCodeUnitCoordinatesCoversLanguageSpecificRoots verifies package, module, crate, and header ownership rules.
func TestCodeUnitCoordinatesCoversLanguageSpecificRoots(t *testing.T) {
	tests := []struct {
		name, language, filePath, kind, logicalPath string
	}{
		{name: "python package", language: basetypes.LanguagePython, filePath: "pkg/__init__.py", kind: basetypes.CodeUnitKindPackage, logicalPath: "pkg"},
		{name: "python module", language: basetypes.LanguagePython, filePath: "pkg/service.py", kind: basetypes.CodeUnitKindModule, logicalPath: "pkg/service"},
		{name: "rust crate", language: basetypes.LanguageRust, filePath: "src/lib.rs", kind: basetypes.CodeUnitKindCrate, logicalPath: "src"},
		{name: "rust module", language: basetypes.LanguageRust, filePath: "src/api/mod.rs", kind: basetypes.CodeUnitKindModule, logicalPath: "src/api"},
		{name: "c header", language: basetypes.LanguageC, filePath: "include/api.h", kind: basetypes.CodeUnitKindHeader, logicalPath: "include/api"},
		{name: "cpp translation unit", language: basetypes.LanguageCpp, filePath: "src/api.cpp", kind: basetypes.CodeUnitKindModule, logicalPath: "src/api"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, logicalPath := identity.CodeUnitCoordinates(&basetypes.Node{Language: test.language, FilePath: test.filePath})
			require.Equal(t, test.kind, kind)
			require.Equal(t, test.logicalPath, logicalPath)
		})
	}
}

// TestBindingTargetUnitReportsAmbiguousAndUnresolved verifies stale target IDs can be cleared deterministically.
func TestBindingTargetUnitReportsAmbiguousAndUnresolved(t *testing.T) {
	binding := graph_store.ImportBinding{Language: basetypes.LanguageTypeScript, ScopeID: "scope", ProjectID: ".", ImportPath: "./service", UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindModule, LogicalPath: "service"}}
	first := &basetypes.Node{Language: basetypes.LanguageJavaScript, ScopeID: "scope", ProjectID: ".", UnitID: "first", UnitKind: basetypes.CodeUnitKindModule, FilePath: "service.js"}
	second := &basetypes.Node{Language: basetypes.LanguageTypeScript, ScopeID: "scope", ProjectID: ".", UnitID: "second", UnitKind: basetypes.CodeUnitKindModule, FilePath: "service.ts"}
	target, candidates, state := importgraph.BindingTargetUnit(binding, []*basetypes.Node{first})
	require.Equal(t, "first", target)
	require.Equal(t, []string{"first"}, candidates)
	require.Equal(t, basetypes.ResolutionResolved, state)
	target, candidates, state = importgraph.BindingTargetUnit(binding, []*basetypes.Node{first, second})
	require.Empty(t, target)
	require.Equal(t, []string{"first", "second"}, candidates)
	require.Equal(t, basetypes.ResolutionAmbiguous, state)
	target, candidates, state = importgraph.BindingTargetUnit(binding, nil)
	require.Empty(t, target)
	require.Empty(t, candidates)
	require.Equal(t, basetypes.ResolutionUnresolved, state)
}

// TestBindingTargetUnitDoesNotCrossAuthoritativeModules verifies module fallback only considers nodes without module metadata.
func TestBindingTargetUnitDoesNotCrossAuthoritativeModules(t *testing.T) {
	binding := graph_store.ImportBinding{Language: basetypes.LanguageGo, ScopeID: "scope", ProjectID: ".", BindingKind: basetypes.ImportBindingKindPackage, UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "example.com/wanted", LogicalPath: "service"}}
	wrong := &basetypes.Node{Language: basetypes.LanguageGo, ScopeID: "scope", ProjectID: ".", UnitID: "wrong", UnitKind: basetypes.CodeUnitKindPackage, FilePath: "service/a.go", Meta: map[string]any{basetypes.MetaModuleName: "example.com/other"}}
	target, candidates, state := importgraph.BindingTargetUnit(binding, []*basetypes.Node{wrong})
	require.Empty(t, target)
	require.Empty(t, candidates)
	require.Equal(t, basetypes.ResolutionUnresolved, state)
	withoutModule := *wrong
	withoutModule.UnitID = "fallback"
	withoutModule.Meta = nil
	target, candidates, state = importgraph.BindingTargetUnit(binding, []*basetypes.Node{wrong, &withoutModule})
	require.Equal(t, "fallback", target)
	require.Equal(t, []string{"fallback"}, candidates)
	require.Equal(t, basetypes.ResolutionResolved, state)
}

// TestBindingTargetUnitHandlesConventionalModuleRoots verifies Rust crate paths and JavaScript index modules.
func TestBindingTargetUnitHandlesConventionalModuleRoots(t *testing.T) {
	tests := []struct {
		name    string
		binding graph_store.ImportBinding
		node    *basetypes.Node
	}{
		{name: "rust crate module", binding: graph_store.ImportBinding{Language: basetypes.LanguageRust, ScopeID: "scope", ProjectID: ".", FilePath: "src/main.rs", BindingKind: basetypes.ImportBindingKindNamed, ImportedName: "run", UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindModule, LogicalPath: "crate/service"}}, node: &basetypes.Node{Name: "run", Language: basetypes.LanguageRust, ScopeID: "scope", ProjectID: ".", UnitID: "rust-service", UnitKind: basetypes.CodeUnitKindModule, FilePath: "src/service.rs"}},
		{name: "typescript directory index", binding: graph_store.ImportBinding{Language: basetypes.LanguageTypeScript, ScopeID: "scope", ProjectID: ".", FilePath: "src/main.ts", ImportPath: "./service", BindingKind: basetypes.ImportBindingKindNamed, ImportedName: "run", UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindModule, LogicalPath: "service"}}, node: &basetypes.Node{Name: "run", Language: basetypes.LanguageJavaScript, ScopeID: "scope", ProjectID: ".", UnitID: "service-index", UnitKind: basetypes.CodeUnitKindModule, FilePath: "src/service/index.js"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.node.UnitID, importgraph.UniqueBindingTargetUnit(test.binding, []*basetypes.Node{test.node}))
		})
	}
}

// TestInteroperableLanguagesShareCodeUnitIdentity verifies language families do not split one physical unit.
func TestInteroperableLanguagesShareCodeUnitIdentity(t *testing.T) {
	tests := []struct {
		name, leftLanguage, rightLanguage, filePath, pkgName string
	}{
		{name: "javascript typescript", leftLanguage: basetypes.LanguageJavaScript, rightLanguage: basetypes.LanguageTypeScript, filePath: "src/service.ts"},
		{name: "java kotlin", leftLanguage: basetypes.LanguageJava, rightLanguage: basetypes.LanguageKotlin, filePath: "src/Service.kt", pkgName: "app.service"},
		{name: "c cpp header", leftLanguage: basetypes.LanguageC, rightLanguage: basetypes.LanguageCpp, filePath: "include/service.h"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			left := &basetypes.Node{Language: test.leftLanguage, FilePath: test.filePath, PkgName: test.pkgName, ScopeID: "scope", ProjectID: "."}
			right := &basetypes.Node{Language: test.rightLanguage, FilePath: test.filePath, PkgName: test.pkgName, ScopeID: "scope", ProjectID: "."}
			identity.ApplyCodeUnitIdentity(left)
			identity.ApplyCodeUnitIdentity(right)
			require.Equal(t, left.UnitID, right.UnitID)
		})
	}
}

// TestBindingLogicalPathResolvesRelativeImports verifies caller-relative module hints become project paths.
func TestBindingLogicalPathResolvesRelativeImports(t *testing.T) {
	tests := []struct {
		name, language, filePath, importPath, logicalPath, want string
	}{
		{name: "javascript sibling", language: basetypes.LanguageJavaScript, filePath: "src/main.js", importPath: "./service", logicalPath: "service", want: "src/service"},
		{name: "python parent", language: basetypes.LanguagePython, filePath: "pkg/sub/main.py", importPath: "..service", logicalPath: "../service", want: "pkg/service"},
		{name: "go module prefix", language: basetypes.LanguageGo, filePath: "cmd/main.go", importPath: "example.com/app/internal/service", logicalPath: "example.com/app/internal/service", want: "internal/service"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			binding := graph_store.ImportBinding{Language: test.language, FilePath: test.filePath, ImportPath: test.importPath, UnitHint: basetypes.CodeUnitHint{LogicalPath: test.logicalPath}}
			if test.name == "go module prefix" {
				binding.UnitHint.ModuleID = "example.com/app"
			}
			require.Equal(t, test.want, importgraph.BindingLogicalPath(binding))
		})
	}
}
