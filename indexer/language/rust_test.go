package language

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestRustCrateRootPreservesWorkspaceCrateLayout(t *testing.T) {
	tests := map[string]string{
		"src/service.rs":             "src",
		"crates/api/src/lib.rs":      "crates/api/src",
		"crates/api/src/http/mod.rs": "crates/api/src",
	}
	for input, want := range tests {
		t.Run(input, func(t *testing.T) {
			require.Equal(t, want, RustCrateRoot(input))
		})
	}
}

func TestResolveRustCodeUnitClassifiesCratesAndModules(t *testing.T) {
	tests := []struct {
		file, kind, logicalPath string
	}{
		{file: `src\lib.rs`, kind: basetypes.CodeUnitKindCrate, logicalPath: "src"},
		{file: "src/main.rs", kind: basetypes.CodeUnitKindCrate, logicalPath: "src"},
		{file: "src/api/mod.rs", kind: basetypes.CodeUnitKindModule, logicalPath: "src/api"},
		{file: "src/api/service.rs", kind: basetypes.CodeUnitKindModule, logicalPath: "src/api/service"},
	}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			kind, logicalPath := ResolveRustCodeUnit(&basetypes.Node{Language: basetypes.LanguageRust, FilePath: test.file})
			require.Equal(t, test.kind, kind)
			require.Equal(t, test.logicalPath, logicalPath)
		})
	}
}

func TestResolveRustCrateIdentityUsesScopeAndModule(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageRust, FilePath: "crates/api/src/lib.rs", ScopeID: "scope", ProjectID: "project", Meta: map[string]any{basetypes.MetaModuleName: "api"}}
	require.Equal(t, "scope\x00project\x00rust\x00crate\x00api\x00crates/api/src", ResolveRustCrateIdentity(node))
	for _, invalid := range []*basetypes.Node{
		nil,
		{Language: basetypes.LanguageGo, FilePath: "main.go", ScopeID: "scope"},
		{Language: basetypes.LanguageRust, FilePath: "src/lib.rs"},
		{Language: basetypes.LanguageRust, FilePath: "", ScopeID: "scope"},
	} {
		require.Empty(t, ResolveRustCrateIdentity(invalid))
	}
}

func TestResolveRustCrateIdentityIncludesCargoTarget(t *testing.T) {
	base := &basetypes.Node{
		Language: basetypes.LanguageRust, ScopeID: "scope", ProjectID: "project", FilePath: "src/lib.rs",
		Meta: map[string]any{basetypes.MetaModuleName: "sample-app", basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved)},
	}
	lib := *base
	lib.Meta = map[string]any{
		basetypes.MetaModuleName: "sample-app", basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved),
		basetypes.MetaRustTargetID: "lib\x00sample_api\x00src/lib.rs",
	}
	bin := *base
	bin.FilePath = "src/main.rs"
	bin.Meta = map[string]any{
		basetypes.MetaModuleName: "sample-app", basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetResolved),
		basetypes.MetaRustTargetID: "bin\x00sample_app\x00src/main.rs",
	}
	libIdentity := ResolveRustCrateIdentity(&lib)
	binIdentity := ResolveRustCrateIdentity(&bin)
	require.Equal(t, "scope\x00project\x00rust\x00crate\x00lib\x00sample_api\x00src/lib.rs\x00src", libIdentity)
	require.Equal(t, "scope\x00project\x00rust\x00crate\x00bin\x00sample_app\x00src/main.rs\x00src", binIdentity)
	require.NotEqual(t, libIdentity, binIdentity)

	ambiguous := *base
	ambiguous.Meta = map[string]any{
		basetypes.MetaModuleName: "sample-app", basetypes.MetaRustTargetState: string(basetypes.RustCrateTargetAmbiguous),
	}
	require.Empty(t, ResolveRustCrateIdentity(&ambiguous))
}

func TestResolveRustAccessRootSupportsMarkers(t *testing.T) {
	node := &basetypes.Node{Language: basetypes.LanguageRust, FilePath: "src/api/service.rs"}
	tests := map[string]string{
		basetypes.AccessRootCurrentModule:            "src/api/service",
		basetypes.AccessRootParentModule:             "src/api",
		basetypes.AccessRootCratePrefix + "api":      "src/api",
		basetypes.AccessRootCurrentPrefix + "shared": "src/api/service/shared",
		basetypes.AccessRootParentPrefix + "shared":  "src/api/shared",
		"src/existing": "src/existing",
	}
	for marker, want := range tests {
		t.Run(marker, func(t *testing.T) {
			require.Equal(t, want, ResolveRustAccessRoot(node, "src/api/service", marker))
		})
	}
}
