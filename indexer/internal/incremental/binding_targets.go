package incremental

import (
	"path"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/moduleindex"
)

// BindingTargetsFile reports whether an import binding can target a file.
// Structured unit IDs take precedence over language module-path inference.
func BindingTargetsFile(absRoot string, binding graph_store.ImportBinding, target string, unitFiles map[string]map[string]struct{}, modules *moduleindex.Index) bool {
	unitIDs := append([]string(nil), binding.CandidateUnitIDs...)
	if binding.TargetUnitID != "" {
		unitIDs = append(unitIDs, binding.TargetUnitID)
	}
	if len(unitIDs) > 0 {
		for _, unitID := range unitIDs {
			if _, ok := unitFiles[unitID][target]; ok {
				return true
			}
		}
		return false
	}
	importPath := strings.TrimSpace(binding.ImportPath)
	if importPath == "" {
		return false
	}
	if strings.HasPrefix(importPath, ".") {
		base := path.Clean(path.Join(path.Dir(binding.FilePath), filepath.ToSlash(importPath)))
		targetStem := strings.TrimSuffix(target, filepath.Ext(target))
		if base == target || base == targetStem {
			return true
		}
		return base == path.Dir(target) && strings.HasPrefix(path.Base(target), "index.")
	}
	if modules == nil {
		return false
	}
	module, ok := modules.LookupRelPath(target, binding.Language)
	if !ok || module.Name == "" {
		return false
	}
	targetAbs := filepath.Join(absRoot, filepath.FromSlash(target))
	relDir, err := filepath.Rel(module.Root, filepath.Dir(targetAbs))
	if err != nil || relDir == ".." || strings.HasPrefix(filepath.ToSlash(relDir), "../") {
		return false
	}
	modulePath := module.Name
	if relDir != "." && relDir != "" {
		modulePath += "/" + filepath.ToSlash(relDir)
	}
	return importPath == modulePath
}
