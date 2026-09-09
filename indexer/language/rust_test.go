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
