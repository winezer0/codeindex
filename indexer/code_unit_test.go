package indexer

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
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

// TestUniqueBindingTargetUnitUsesJavaNamespaceHint verifies class paths resolve to their namespace unit.
func TestUniqueBindingTargetUnitUsesJavaNamespaceHint(t *testing.T) {
	node := &basetypes.Node{Name: "List", Language: basetypes.LanguageJava, PkgName: "java.util", ScopeID: "scope", ProjectID: ".", UnitID: "java-util"}
	binding := graph_store.ImportBinding{Language: basetypes.LanguageJava, ScopeID: "scope", ProjectID: ".", ImportPath: "java/util/List", ImportedName: "List", BindingKind: basetypes.ImportBindingKindNamed, UnitHint: basetypes.CodeUnitHint{UnitKind: basetypes.CodeUnitKindNamespace, LogicalPath: "java/util"}}
	require.Equal(t, "java-util", uniqueBindingTargetUnit(binding, []*basetypes.Node{node}))
}
