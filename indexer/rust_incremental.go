package indexer

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/indexer/internal/sourcewalk"
	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/moduleindex"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func cargoManifestPaths(paths []string) []string {
	manifests := make([]string, 0)
	for _, path := range paths {
		if strings.EqualFold(filepath.Base(filepath.FromSlash(path)), "Cargo.toml") {
			manifests = append(manifests, path)
		}
	}
	return manifests
}

func rustCargoPackageSources(root string, manifests []string, contexts []*precontext.Context, walked []sourcewalk.WalkedFile) ([]string, error) {
	manifestSet := make(map[string]struct{}, len(manifests))
	for _, manifest := range manifests {
		rel, err := scope.NormalizeRepositoryPath(manifest)
		if err != nil {
			return nil, err
		}
		manifestSet[rel] = struct{}{}
	}
	if len(manifestSet) == 0 {
		return nil, nil
	}
	selected := make(map[string]struct{})
	for _, file := range walked {
		if !strings.EqualFold(file.Language, basetypes.LanguageRust) {
			continue
		}
		rel, err := scope.RepositoryFilePath(root, file.Path)
		if err != nil {
			return nil, err
		}
		for _, pc := range contexts {
			if pc == nil || pc.ModuleIndex == nil {
				continue
			}
			module, ok := pc.ModuleIndex.LookupRelPath(rel, basetypes.LanguageRust)
			if !ok || module.Ecosystem != moduleindex.EcosystemCargo || module.ManifestPath == "" {
				continue
			}
			manifestPath, err := scope.RepositoryFilePath(root, filepath.Join(module.Root, module.ManifestPath))
			if err != nil {
				return nil, err
			}
			if _, ok := manifestSet[manifestPath]; ok {
				selected[rel] = struct{}{}
				break
			}
		}
	}
	paths := make([]string, 0, len(selected))
	for path := range selected {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}
