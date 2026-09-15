package calltarget

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestUniqueImportedValueDeclarationPrefersPackageDeclaration(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeReads}
	variable := &basetypes.Node{ID: "variable", Kind: basetypes.KindVariable, Name: "DataSourceName", PkgName: "conf"}
	candidates := []*basetypes.Node{
		{ID: "config", Kind: basetypes.KindConfigKey, Name: "DataSourceName", PkgName: "conf"},
		{ID: "local", Kind: basetypes.KindLocal, Name: "DataSourceName", PkgName: "conf"},
		variable,
	}
	got := uniqueImportedValueDeclaration(edge, importedSymbol{declaredPackageName: "conf"}, candidates)
	if got != variable {
		t.Fatalf("selected declaration = %#v, want %#v", got, variable)
	}
}

func TestUniqueImportedValueDeclarationRejectsAmbiguousDeclarations(t *testing.T) {
	edge := &basetypes.Edge{Kind: basetypes.EdgeReads}
	candidates := []*basetypes.Node{
		{ID: "first", Kind: basetypes.KindVariable, PkgName: "conf"},
		{ID: "second", Kind: basetypes.KindConstant, PkgName: "conf"},
	}
	if got := uniqueImportedValueDeclaration(edge, importedSymbol{declaredPackageName: "conf"}, candidates); got != nil {
		t.Fatalf("ambiguous declaration selected: %#v", got)
	}
}
