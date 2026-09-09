package indexer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/parser/basetypes"
)

// TestApplyCodeUnitIdentitySeparatesPackageNameFromDirectory verifies Go package display names do not define unit identity.
func TestApplyCodeUnitIdentitySeparatesPackageNameFromDirectory(t *testing.T) {
	first := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "internal/auth/a.go", PkgName: "auth", ScopeID: "scope", ProjectID: "."}
	second := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "internal/auth/b.go", PkgName: "renamed", ScopeID: "scope", ProjectID: "."}
	applyCodeUnitIdentity(first)
	applyCodeUnitIdentity(second)
	require.Equal(t, first.UnitID, second.UnitID)
	require.Equal(t, basetypes.CodeUnitKindPackage, first.UnitKind)
}

func TestIndexContextAppliesCanonicalScope(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "service/run.go"}
	context := IndexContext{WorkspaceID: "workspace", RepoPrefix: "repo", ProjectID: "project", ScopeID: "scope"}
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	if node.WorkspaceID != "workspace" || node.RepoPrefix != "repo" || node.ProjectID != "project" || node.ScopeID != "scope" {
		t.Fatalf("scope fields = %+v", node)
	}
	if node.UnitKind != basetypes.CodeUnitKindPackage || node.UnitID == "" {
		t.Fatalf("unit identity = kind %q id %q", node.UnitKind, node.UnitID)
	}
}

func TestIndexContextAppliesBuildIdentityProvider(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageCSharp, FilePath: "service.cs"}
	context := IndexContext{ProjectID: "project", ScopeID: "scope", BuildIdentityProvider: buildidentity.ProviderFunc(func(buildidentity.Request) (buildidentity.Identity, error) {
		return buildidentity.Identity{AssemblyID: "assembly:service"}, nil
	})}
	if err := context.ApplyNode(node); err != nil {
		t.Fatal(err)
	}
	if got := node.Meta[basetypes.MetaAssemblyID]; got != "assembly:service" {
		t.Fatalf("assembly identity = %v", got)
	}
}

func TestDefaultConfigIncludesManifestIdentityProvider(t *testing.T) {
	if DefaultConfig().BuildIdentityProvider == nil {
		t.Fatal("default config has no build identity provider")
	}
}

func TestIndexContextRejectsIncompleteIdentity(t *testing.T) {
	tests := []IndexContext{{ScopeID: "scope"}, {ProjectID: "project"}}
	for _, context := range tests {
		if err := context.ApplyNode(&basetypes.Node{}); err == nil {
			t.Fatalf("context %+v was accepted", context)
		}
	}
	if err := (IndexContext{ProjectID: "project", ScopeID: "scope"}).ApplyNode(nil); err == nil {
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
			root, restricted := goInternalAccessRoot(tt.path)
			require.Equal(t, tt.restricted, restricted)
			require.Equal(t, tt.root, root)
		})
	}
}

// TestApplyCodeUnitIdentityStampsGoInternalBoundary verifies persisted node metadata.
func TestApplyCodeUnitIdentityStampsGoInternalBoundary(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageGo, FilePath: "app/internal/service/run.go", ScopeID: "scope", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo"}
	applyCodeUnitIdentity(node)
	require.Equal(t, []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeDirectorySubtree, Root: "app", Identity: "workspace::repo::project", Origin: basetypes.AccessBoundaryOriginContainer}}, basetypes.AccessBoundaries(node))
	require.Equal(t, basetypes.AccessBoundaryState(basetypes.AccessBoundaryStateComplete), node.AccessBoundaryState)
}

func TestApplyCodeUnitIdentityDoesNotProjectNamespaceToAssembly(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageCSharp, FilePath: "service.cs", PkgName: "Acme.Service", ScopeID: "scope", ProjectID: "project", WorkspaceID: "workspace", RepoPrefix: "repo", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityInternal}}
	basetypes.NormalizeDeclarationAccess(node)
	applyCodeUnitIdentity(node)
	boundaries := basetypes.AccessBoundaries(node)
	require.Len(t, boundaries, 1)
	require.Empty(t, boundaries[0].Identity)
	require.Equal(t, basetypes.AccessBoundaryState(basetypes.AccessBoundaryStateIncomplete), node.AccessBoundaryState)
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
			basetypes.AppendAccessBoundary(node, basetypes.AccessBoundaryFact{Scope: basetypes.AccessScopeDirectorySubtree, Root: test.marker, Origin: basetypes.AccessBoundaryOriginDeclaration})
			applyCodeUnitIdentity(node)
			require.Equal(t, []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeDirectorySubtree, Root: test.want, Identity: "workspace::repo::project", Origin: basetypes.AccessBoundaryOriginDeclaration}}, basetypes.AccessBoundaries(node))
		})
	}
}

// TestApplyFriendProjectAccessCanonicalizesConfiguredUnits verifies language-neutral friend grants.
func TestApplyFriendProjectAccessCanonicalizesConfiguredUnits(t *testing.T) {
	tests := []struct{ language, file string }{
		{language: basetypes.LanguageCSharp, file: "service.cs"},
		{language: basetypes.LanguageKotlin, file: "service.kt"},
		{language: basetypes.LanguageRust, file: "service.rs"},
	}
	for _, test := range tests {
		t.Run(test.language, func(t *testing.T) {
			idx := &Indexer{config: IndexConfig{FriendProjects: map[string][]string{"service": {"tests", "tests", ""}}}}
			node := &basetypes.Node{Language: test.language, FilePath: test.file, ScopeID: "scope", ProjectID: "service", WorkspaceID: "workspace", RepoPrefix: "repo", Meta: map[string]any{basetypes.MetaVisibility: basetypes.VisibilityInternal}}
			basetypes.NormalizeDeclarationAccess(node)
			applyCodeUnitIdentity(node)
			idx.applyFriendProjectAccess(node)
			require.Equal(t, []basetypes.AccessGrant{{Identity: "workspace::repo::tests", Origin: basetypes.AccessGrantOriginConfiguration}}, basetypes.AccessBoundaries(node)[0].Grants)
		})
	}
}

// TestUniqueBindingTargetUnitUsesJavaNamespaceHint verifies class paths resolve to their namespace unit.
func TestUniqueBindingTargetUnitUsesJavaNamespaceHint(t *testing.T) {
	node := &basetypes.Node{Name: "List", Language: basetypes.LanguageJava, PkgName: "java.util", ScopeID: "scope", ProjectID: ".", UnitID: "java-util", UnitKind: basetypes.CodeUnitKindNamespace}
	binding := graph_store.ImportBinding{Language: basetypes.LanguageJava, ScopeID: "scope", ProjectID: ".", ImportPath: "java/util/List", ImportedName: "List", BindingKind: basetypes.ImportBindingKindNamed, UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindNamespace, LogicalPath: "java/util"}}
	require.Equal(t, "java-util", uniqueBindingTargetUnit(binding, []*basetypes.Node{node}))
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
			kind, logicalPath := codeUnitCoordinates(&basetypes.Node{Language: test.language, FilePath: test.filePath})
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
	target, candidates, state := bindingTargetUnit(binding, []*basetypes.Node{first})
	require.Equal(t, "first", target)
	require.Equal(t, []string{"first"}, candidates)
	require.Equal(t, basetypes.ResolutionResolved, state)
	target, candidates, state = bindingTargetUnit(binding, []*basetypes.Node{first, second})
	require.Empty(t, target)
	require.Equal(t, []string{"first", "second"}, candidates)
	require.Equal(t, basetypes.ResolutionAmbiguous, state)
	target, candidates, state = bindingTargetUnit(binding, nil)
	require.Empty(t, target)
	require.Empty(t, candidates)
	require.Equal(t, basetypes.ResolutionUnresolved, state)
}

// TestBindingTargetUnitDoesNotCrossAuthoritativeModules verifies module fallback only considers nodes without module metadata.
func TestBindingTargetUnitDoesNotCrossAuthoritativeModules(t *testing.T) {
	binding := graph_store.ImportBinding{Language: basetypes.LanguageGo, ScopeID: "scope", ProjectID: ".", BindingKind: basetypes.ImportBindingKindPackage, UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindPackage, ModuleID: "example.com/wanted", LogicalPath: "service"}}
	wrong := &basetypes.Node{Language: basetypes.LanguageGo, ScopeID: "scope", ProjectID: ".", UnitID: "wrong", UnitKind: basetypes.CodeUnitKindPackage, FilePath: "service/a.go", Meta: map[string]any{basetypes.MetaModuleName: "example.com/other"}}
	target, candidates, state := bindingTargetUnit(binding, []*basetypes.Node{wrong})
	require.Empty(t, target)
	require.Empty(t, candidates)
	require.Equal(t, basetypes.ResolutionUnresolved, state)
	withoutModule := *wrong
	withoutModule.UnitID = "fallback"
	withoutModule.Meta = nil
	target, candidates, state = bindingTargetUnit(binding, []*basetypes.Node{wrong, &withoutModule})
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
			require.Equal(t, test.node.UnitID, uniqueBindingTargetUnit(test.binding, []*basetypes.Node{test.node}))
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
			applyCodeUnitIdentity(left)
			applyCodeUnitIdentity(right)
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
			require.Equal(t, test.want, bindingLogicalPath(binding))
		})
	}
}
