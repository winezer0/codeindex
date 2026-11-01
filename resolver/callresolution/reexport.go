package callresolution

import (
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

// ReExportEntry describes one matching re-export hop.
type ReExportEntry = importbinding.ReExportEntry

// ReExportIndex exposes matching re-export hops for one file and symbol.
type ReExportIndex = importbinding.ReExportIndex

// ResolveReExport follows re-export hops and returns one globally unique candidate.
func ResolveReExport(fileID, name string, index ReExportIndex) *basetypes.Node {
	return importbinding.ResolveReExport(fileID, name, index)
}
