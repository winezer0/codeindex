package qualitybaseline

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestSummarizeImports(t *testing.T) {
	edges := []*basetypes.Edge{
		{From: "file", To: "module", Kind: basetypes.EdgeDependsOnModule},
		nil,
	}
	bindings := []graph_store.ImportBinding{
		{FilePath: "main.go", ImportSiteID: "site-1", ImportPath: "a", BindingKind: basetypes.ImportBindingKindNamed, ResolutionState: basetypes.ResolutionResolved},
		{FilePath: "main.go", ImportSiteID: "site-2", ImportPath: "b", BindingKind: basetypes.ImportBindingKindNamed, ResolutionState: basetypes.ResolutionAmbiguous},
		{FilePath: "main.go", ImportSiteID: "site-3", ImportPath: "c", BindingKind: basetypes.ImportBindingKindSideEffect, ResolutionState: basetypes.ResolutionUnresolved},
	}

	require.Equal(t, ImportBaseline{
		ImportRelationCount:       3,
		ReExportRelationCount:     0,
		ModuleDependencyEdgeCount: 1,
		BindingCount:              3,
		BindingKinds: map[string]int{
			basetypes.ImportBindingKindNamed:      2,
			basetypes.ImportBindingKindSideEffect: 1,
		},
		BindingResolutionStates: map[string]int{
			basetypes.ResolutionStateResolvedName:   1,
			basetypes.ResolutionStateAmbiguousName:  1,
			basetypes.ResolutionStateUnresolvedName: 1,
		},
	}, SummarizeImports(nil, edges, bindings))
}

func TestSummarizeImportsDistinguishesBindingsFromProjectedRelations(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{FilePath: "main.go", ImportSiteID: "site-1", ImportPath: "pkg", LocalName: "A", BindingKind: basetypes.ImportBindingKindNamed},
		{FilePath: "main.go", ImportSiteID: "site-1", ImportPath: "pkg", LocalName: "B", BindingKind: basetypes.ImportBindingKindNamed},
	}
	report := SummarizeImports(nil, nil, bindings)
	require.Equal(t, 2, report.BindingCount)
	require.Equal(t, 1, report.ImportRelationCount)
}

func TestSummarizeImportsEmpty(t *testing.T) {
	require.Equal(t, ImportBaseline{
		BindingKinds:            map[string]int{},
		BindingResolutionStates: map[string]int{},
	}, SummarizeImports(nil, nil, nil))
}
