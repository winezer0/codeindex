package indexer

import (
	"context"
	"fmt"
	"reflect"

	"github.com/winezer0/codeindex/precontext/moduleindex"
)

// replayContextHash fingerprints observable Phase 0 indexes without persisting mutexes or caches.
func replayContextHash(idx *Indexer) (string, error) {
	pc := idx.prectx
	if pc == nil || pc.PackageIndex == nil || pc.ProjectIndex == nil || pc.ModuleIndex == nil || pc.TSAliasCache == nil {
		return "", fmt.Errorf("fixture requires complete Phase 0 indexes")
	}
	if len(pc.Errors) > 0 {
		return "", fmt.Errorf("fixture Phase 0 has errors: %v", pc.Errors)
	}
	packages := make(map[string][]string)
	for _, name := range pc.PackageIndex.Packages() {
		packages[name] = pc.PackageIndex.PackageToDirs(name)
	}
	projects := pc.ProjectIndex.Projects()
	modules := make(map[string][]moduleindex.Module)
	for _, project := range projects {
		modules[project.RelRoot] = pc.ModuleIndex.ModulesForProject(project.RelRoot)
	}
	aliases, err := pc.TSAliasCache.LoadCollectionContext(context.Background(), pc.Repo.RepoPrefix, pc.Repo.RootPath)
	if err != nil {
		return "", err
	}
	config := reflect.ValueOf(replayConfig())
	options := make(map[string]any)
	for i := 0; i < config.NumField(); i++ {
		name := config.Type().Field(i).Name
		switch name {
		case "Progress", "ProgressPublisher":
			continue
		case "BuildIdentityProvider":
			options[name] = config.Field(i).Elem().Type().String()
		default:
			options[name] = config.Field(i).Interface()
		}
	}
	return replayValueHash([]any{options, pc.Repo, pc.Manifests, pc.Workspace, pc.Members, projects, modules, pc.PackageIndex.ModulePath(), packages, aliases.Maps()})
}
