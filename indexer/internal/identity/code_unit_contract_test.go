package identity

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestCodeUnitCoordinatesPreserveLanguageBoundaries pins actual namespace, header and package identities.
func TestCodeUnitCoordinatesPreserveLanguageBoundaries(t *testing.T) {
	for _, test := range []struct{ name, language, file, pkg, kind, path string }{
		{"go", basetypes.LanguageGo, "src/main.go", "", basetypes.CodeUnitKindPackage, "src"},
		{"namespace", basetypes.LanguageJava, "src/Main.java", "demo.api", basetypes.CodeUnitKindNamespace, "demo/api"},
		{"namespace-fallback", basetypes.LanguageCSharp, "src/Main.cs", "", basetypes.CodeUnitKindNamespace, "src"},
		{"header", basetypes.LanguageCpp, "inc/main.HPP", "", basetypes.CodeUnitKindHeader, "inc/main"},
		{"translation-unit", basetypes.LanguageC, "src/main.c", "", basetypes.CodeUnitKindModule, "src/main"},
		{"python-package", basetypes.LanguagePython, "src/__init__.py", "", basetypes.CodeUnitKindPackage, "src"},
		{"script", basetypes.LanguageTypeScript, "src/main.ts", "", basetypes.CodeUnitKindModule, "src/main"},
		{"other-package", "other", "src/file.ext", "named", basetypes.CodeUnitKindPackage, "named"},
		{"other-module", "other", "src/file.ext", "", basetypes.CodeUnitKindModule, "src/file"},
	} {
		t.Run(test.name, func(t *testing.T) {
			kind, path := CodeUnitCoordinates(&basetypes.Node{Language: test.language, FilePath: test.file, PkgName: test.pkg})
			require.Equal(t, test.kind, kind)
			require.Equal(t, test.path, path)
		})
	}
	for _, test := range []struct {
		path, root string
		restricted bool
	}{{"src/pkg/file.go", "", false}, {"internal/file.go", ".", true}, {"src/internal/nested/internal/file.go", "src/internal/nested", true}} {
		root, ok := GoInternalAccessRoot(test.path)
		require.Equal(t, test.root, root)
		require.Equal(t, test.restricted, ok)
	}
	require.Equal(t, "file", SourceModulePath("file"))
	require.Empty(t, CodeUnitModuleID(nil))
	require.Empty(t, rustTargetID(nil))
	require.Empty(t, rustTargetState(nil))
	require.Empty(t, buildIdentityMeta(nil, "key"))
	require.Empty(t, projectAccessIdentity(nil))
	n := &basetypes.Node{Language: basetypes.LanguageRust, Meta: map[string]any{basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved), basetypes.MetaRustTargetID: " target ", basetypes.MetaModuleName: " module "}}
	require.Equal(t, "target", CodeUnitModuleID(n))
	n.Meta[basetypes.MetaRustTargetState] = "unknown"
	require.Equal(t, "module", CodeUnitModuleID(n))
}

// TestBoundaryMaterializationRetainsIncompleteFacts exercises scoped grants and malformed boundaries.
func TestBoundaryMaterializationRetainsIncompleteFacts(t *testing.T) {
	ApplyCodeUnitIdentity(nil)
	for _, boundary := range []basetypes.AccessScopeFact{
		{Scope: basetypes.AccessScopeFile}, {Scope: basetypes.AccessScopePackage}, {Scope: basetypes.AccessScopeModule}, {Scope: basetypes.AccessScopeProject}, {Scope: basetypes.AccessScopeCrate}, {Scope: basetypes.AccessScopeCompilationModule}, {Scope: basetypes.AccessScopeAssembly}, {Scope: basetypes.AccessScopeDirectorySubtree, Root: "src"},
	} {
		n := identityNode("test")
		options := identityOptions(t)
		n.ScopeID, n.WorkspaceID, n.RepoPrefix, n.ProjectID = options.ScopeID, options.WorkspaceID, options.RepoPrefix, options.ProjectID
		n.AccessScopes = []basetypes.AccessScopeFact{boundary}
		ApplyCodeUnitIdentity(n)
		require.NotEmpty(t, n.UnitID)
		require.NotEqual(t, basetypes.AccessScopeStateParsed, n.AccessScopeState)
	}
	for _, boundary := range []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeUnrestricted}, {Scope: basetypes.AccessScopeProject}, {Scope: basetypes.AccessScopeDirectorySubtree, Identity: "project"}} {
		n := &basetypes.Node{ScopeID: "scope", AccessScopeState: basetypes.AccessScopeStateParsed, AccessScopes: []basetypes.AccessScopeFact{boundary}}
		ApplyCodeUnitIdentity(n)
		if boundary.Scope == basetypes.AccessScopeUnrestricted {
			require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateComplete), n.AccessScopeState)
		} else {
			require.Equal(t, basetypes.AccessScopeState(basetypes.AccessScopeStateIncomplete), n.AccessScopeState)
		}
	}
	materializeScopedBoundaryState(nil)
}
