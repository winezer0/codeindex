package indexer

import (
	"fmt"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/codeindex/scope"
)

// resetBuildIdentityProvider clears identities tied to an earlier Phase 0 snapshot.
func (idx *Indexer) resetBuildIdentityProvider() {
	if idx == nil {
		return
	}
	if resetter, ok := idx.config.BuildIdentityProvider.(buildidentity.CacheResetter); ok {
		resetter.Reset()
	}
}

// scopeIDForProject builds the canonical scope for a precontext project.
func (idx *Indexer) scopeIDForProject(projectID string) (string, error) {
	if idx == nil || idx.prectx == nil {
		return "", fmt.Errorf("indexer parser precontext is unavailable")
	}
	value, err := scope.BuildScopeID(idx.prectx.Repo.WorkspaceID, idx.prectx.Repo.RepoPrefix, projectID)
	if err != nil {
		return "", fmt.Errorf("build project scope %q: %w", projectID, err)
	}
	return value, nil
}

// projectIDForRelPath resolves the project owning a repository-relative file.
func (idx *Indexer) projectIDForRelPath(relPath string) string {
	language, _ := idx.transforms.EffectiveLanguage(relPath, nil)
	return idx.projectIDForRelPathLanguage(relPath, language)
}

// projectIDForRelPathLanguage resolves language-specific module ownership first.
func (idx *Indexer) projectIDForRelPathLanguage(relPath, language string) string {
	if idx == nil || idx.prectx == nil {
		return "."
	}
	if idx.prectx.ModuleIndex != nil && language != "" {
		if module, ok := idx.prectx.ModuleIndex.LookupRelPath(relPath, language); ok && module.ProjectID != "" {
			return module.ProjectID
		}
	}
	if idx.prectx.ProjectIndex == nil {
		return "."
	}
	project, ok := idx.prectx.ProjectIndex.LookupRelPath(relPath)
	if !ok || project.ID == "" {
		return "."
	}
	return project.ID
}

// projectRootForID returns the Phase 0 root for an exact project identity.
func (idx *Indexer) projectRootForID(projectID string) string {
	if idx != nil && idx.prectx != nil && idx.prectx.ProjectIndex != nil {
		if project, ok := idx.prectx.ProjectIndex.LookupID(projectID); ok && project.Root != "" {
			return project.Root
		}
	}
	if idx == nil {
		return ""
	}
	return idx.rootPath
}
