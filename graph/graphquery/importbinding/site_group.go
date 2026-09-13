package importbinding

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
)

// ImportSiteGroup contains every binding emitted by one import statement and path.
type ImportSiteGroup struct {
	Identity     string
	WorkspaceID  string
	RepoPrefix   string
	ProjectID    string
	ScopeID      string
	FilePath     string
	ImportSiteID string
	ImportPath   string
	Bindings     []graph_store.ImportBinding
}

// GroupBindingsBySite groups bindings by complete scope, file, import site, and import path.
func GroupBindingsBySite(bindings []graph_store.ImportBinding) ([]ImportSiteGroup, error) {
	groups := make(map[string]*ImportSiteGroup)
	keys := make([]string, 0)
	for _, binding := range bindings {
		binding.FilePath = canonicalPath(binding.FilePath)
		binding.ImportSiteID = strings.TrimSpace(binding.ImportSiteID)
		if binding.ImportSiteID == "" {
			return nil, fmt.Errorf("group import bindings: import site ID is required for %s", binding.FilePath)
		}
		key := strings.Join([]string{binding.WorkspaceID, binding.RepoPrefix, binding.ProjectID, binding.ScopeID, binding.FilePath, binding.ImportSiteID, binding.ImportPath}, "\x00")
		group, exists := groups[key]
		if !exists {
			group = &ImportSiteGroup{
				Identity: stableIdentity(key), WorkspaceID: binding.WorkspaceID, RepoPrefix: binding.RepoPrefix,
				ProjectID: binding.ProjectID, ScopeID: binding.ScopeID, FilePath: binding.FilePath,
				ImportSiteID: binding.ImportSiteID, ImportPath: binding.ImportPath,
			}
			groups[key] = group
			keys = append(keys, key)
		}
		group.Bindings = append(group.Bindings, binding)
	}
	sort.Strings(keys)
	result := make([]ImportSiteGroup, 0, len(keys))
	for _, key := range keys {
		group := groups[key]
		sortImportBindings(group.Bindings)
		result = append(result, *group)
	}
	return result, nil
}
