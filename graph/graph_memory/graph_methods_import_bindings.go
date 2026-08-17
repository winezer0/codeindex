package graph_memory

import (
	"context"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

var _ graph_store.ImportBindingCleaner = (*Graph)(nil)

// ReplaceImportBindings replaces all bindings produced by one source file.
func (g *Graph) ReplaceImportBindings(repoPrefix, filePath string, bindings []graph_store.ImportBinding) error {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	key := importBindingFileKey(repoPrefix, filePath)
	if len(bindings) == 0 {
		delete(g.importBindings, key)
		return nil
	}
	stored := make([]graph_store.ImportBinding, len(bindings))
	copy(stored, bindings)
	g.importBindings[key] = stored
	return nil
}

// DrainImportBindings returns all import bindings and releases their in-memory storage.
func (g *Graph) DrainImportBindings() []graph_store.ImportBinding {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()

	bindings := make([]graph_store.ImportBinding, 0)
	for _, rows := range g.importBindings {
		bindings = append(bindings, rows...)
	}
	g.importBindings = make(map[string][]graph_store.ImportBinding)
	sort.Slice(bindings, func(i, j int) bool {
		left, right := bindings[i], bindings[j]
		if left.RepoPrefix != right.RepoPrefix {
			return left.RepoPrefix < right.RepoPrefix
		}
		if left.FilePath != right.FilePath {
			return left.FilePath < right.FilePath
		}
		if left.ProjectID != right.ProjectID {
			return left.ProjectID < right.ProjectID
		}
		if left.StartLine != right.StartLine {
			return left.StartLine < right.StartLine
		}
		if left.StartCol != right.StartCol {
			return left.StartCol < right.StartCol
		}
		return left.LocalName < right.LocalName
	})
	return bindings
}

// DeleteImportBindings removes bindings for one repository file.
func (g *Graph) DeleteImportBindings(repoPrefix, filePath string) error {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	delete(g.importBindings, importBindingFileKey(repoPrefix, filePath))
	return nil
}

// UpsertImportBindings replaces bindings with the same source location.
func (g *Graph) UpsertImportBindings(bindings []graph_store.ImportBinding) error {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	for _, binding := range bindings {
		key := importBindingFileKey(binding.RepoPrefix, binding.FilePath)
		current := g.importBindings[key]
		updated := false
		for i := range current {
			if current[i].ProjectID == binding.ProjectID && current[i].StartLine == binding.StartLine && current[i].StartCol == binding.StartCol {
				if current[i].ResolutionSource != basetypes.ImportBindingSourceUserConfig {
					current[i] = binding
				}
				updated = true
				break
			}
		}
		if !updated {
			g.importBindings[key] = append(current, binding)
		}
	}
	return nil
}

// FindImportBinding finds a local import name in one source file.
func (g *Graph) FindImportBinding(repoPrefix, projectID, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	bindings, err := g.ListImportBindings(repoPrefix, projectID, filePath)
	if err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	for _, binding := range bindings {
		if binding.LocalName == localName {
			return binding, true, nil
		}
	}
	return graph_store.ImportBinding{}, false, nil
}

// ListImportBindings returns file bindings in deterministic resolution order.
func (g *Graph) ListImportBindings(repoPrefix, projectID, filePath string) ([]graph_store.ImportBinding, error) {
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	bindings := make([]graph_store.ImportBinding, 0)
	for _, binding := range g.importBindings[importBindingFileKey(repoPrefix, filePath)] {
		if binding.ProjectID == projectID {
			bindings = append(bindings, binding)
		}
	}
	sort.Slice(bindings, func(i, j int) bool { return importBindingLess(bindings[i], bindings[j]) })
	return bindings, nil
}

// FindImportBindingContext is the context-aware binding lookup.
func (g *Graph) FindImportBindingContext(ctx context.Context, repoPrefix, projectID, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	if err := ctx.Err(); err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	binding, found, err := g.FindImportBinding(repoPrefix, projectID, filePath, localName)
	if err != nil {
		return graph_store.ImportBinding{}, false, err
	}
	return binding, found, ctx.Err()
}

// ListImportBindingsContext is the context-aware binding list lookup.
func (g *Graph) ListImportBindingsContext(ctx context.Context, repoPrefix, projectID, filePath string) ([]graph_store.ImportBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bindings, err := g.ListImportBindings(repoPrefix, projectID, filePath)
	if err != nil {
		return nil, err
	}
	return bindings, ctx.Err()
}

func importBindingLess(left, right graph_store.ImportBinding) bool {
	if importBindingPriority(left.ResolutionSource) != importBindingPriority(right.ResolutionSource) {
		return importBindingPriority(left.ResolutionSource) < importBindingPriority(right.ResolutionSource)
	}
	if left.StartLine != right.StartLine {
		return left.StartLine < right.StartLine
	}
	return left.StartCol < right.StartCol
}

func importBindingPriority(source string) int {
	switch source {
	case basetypes.ImportBindingSourceUserConfig:
		return 0
	case basetypes.ImportBindingSourceGoPackages:
		return 1
	default:
		return 2
	}
}

func importBindingFileKey(repoPrefix, filePath string) string {
	return repoPrefix + "\x00" + filePath
}

func (g *Graph) deleteImportBindingsForRepo(repoPrefix string) {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	prefix := repoPrefix + "\x00"
	for key := range g.importBindings {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(g.importBindings, key)
		}
	}
}
