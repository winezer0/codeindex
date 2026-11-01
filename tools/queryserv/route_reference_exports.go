package queryserv

import (
	"path/filepath"

	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

const routeExportWildcard = "*"

type routeExportIndex struct {
	index *routeReferenceIndex
	scope routeReferenceFile
}

// ReExportEntries projects persisted export identities into the shared bounded traversal.
func (exports routeExportIndex) ReExportEntries(unit, name string) []importbinding.ReExportEntry {
	var result []importbinding.ReExportEntry
	for _, node := range exports.index.nodes {
		if !routeReferenceNodeAllowed(exports.scope, node) || node.UnitID != unit || node.Name != name {
			continue
		}
		if _, allowed := exports.index.paths[filepath.ToSlash(node.FilePath)]; !allowed {
			return []importbinding.ReExportEntry{{Unresolved: true}}
		}
		if node.Meta[basetypes.MetaIsExported] == true {
			result = append(result, importbinding.ReExportEntry{Candidate: node})
		}
	}
	for key, file := range exports.index.fileNodes {
		if key.scope != exports.scope.scope || file.UnitID != unit {
			continue
		}
		for _, binding := range exports.index.imports[key] {
			if binding.BindingKind != basetypes.ImportBindingKindReExport || binding.ExportedName != name && binding.ExportedName != routeExportWildcard {
				continue
			}
			if binding.ResolutionState != basetypes.ResolutionResolved || binding.TargetUnitID == "" {
				result = append(result, importbinding.ReExportEntry{Unresolved: true})
				continue
			}
			targetName := binding.ImportedName
			if targetName == "" || targetName == routeExportWildcard {
				targetName = name
			}
			result = append(result, importbinding.ReExportEntry{TargetFileID: binding.TargetUnitID, TargetName: targetName})
		}
	}
	return result
}
