package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

// TestRouteExportIdentity checks renamed exports, unresolved branches, and frozen-scope exclusion.
func TestRouteExportIdentity(t *testing.T) {
	for _, test := range []struct {
		name              string
		state             basetypes.ResolutionState
		include, resolved bool
	}{
		{"renamed", basetypes.ResolutionResolved, true, true},
		{"unresolved hop", basetypes.ResolutionUnresolved, true, false},
		{"excluded source", basetypes.ResolutionResolved, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			key := routeReferenceFile{path: "barrel.js"}
			file := &basetypes.Node{ID: "barrel", Kind: basetypes.KindFile, FilePath: key.path, UnitID: "barrel"}
			index := routeReferenceIndex{nodes: []*basetypes.Node{{ID: "auth", Kind: basetypes.KindFunction, Name: "original", FilePath: "auth.js", UnitID: "auth", Meta: map[string]any{basetypes.MetaIsExported: true}}},
				fileNodes: map[routeReferenceFile]*basetypes.Node{key: file},
				imports:   map[routeReferenceFile][]graph_store.ImportBinding{key: {{BindingKind: basetypes.ImportBindingKindReExport, ExportedName: "renamed", ImportedName: "original", TargetUnitID: "auth", ResolutionState: test.state}}},
				paths:     map[string]struct{}{}}
			if test.include {
				index.paths["auth.js"] = struct{}{}
			}
			target := importbinding.ResolveReExport("barrel", "renamed", routeExportIndex{index: &index, scope: key})
			if test.resolved {
				require.NotNil(t, target)
				require.Equal(t, "auth", target.ID)
			} else {
				require.Nil(t, target)
			}
		})
	}
}
