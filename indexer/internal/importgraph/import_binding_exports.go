package importgraph

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// addExportedUnits indexes explicit re-export names on their owning module, preserving hop identity.
func (index bindingUnitIndex) addExportedUnits(nodes []*basetypes.Node, bindings []graph_store.ImportBinding) {
	files := make(map[string][]*basetypes.Node)
	for _, node := range nodes {
		if node == nil || node.Kind != basetypes.KindFile || node.UnitID == "" {
			continue
		}
		key := bindingFileKey(node.ScopeID, node.ProjectID, node.Language, node.FilePath)
		files[key] = append(files[key], node)
	}
	for _, binding := range bindings {
		if binding.BindingKind != basetypes.ImportBindingKindReExport || binding.ExportedName == "" || binding.ExportedName == "*" {
			continue
		}
		key := bindingFileKey(binding.ScopeID, binding.ProjectID, binding.Language, binding.FilePath)
		for _, owner := range files[key] {
			if owner.WorkspaceID != binding.WorkspaceID || owner.RepoPrefix != binding.RepoPrefix {
				continue
			}
			for _, coordinate := range nodeUnitCoordinates(owner) {
				index.add(owner, coordinate, binding.ExportedName)
			}
		}
	}
}
