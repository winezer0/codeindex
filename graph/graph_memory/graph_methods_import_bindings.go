package graph_memory

import (
	"context"
	"fmt"
	"sort"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

var (
	_ graph_store.ScopedImportBindingWriter  = (*Graph)(nil)
	_ graph_store.ScopedImportBindingCleaner = (*Graph)(nil)
	_ graph_store.ScopedImportBindingReader  = (*Graph)(nil)
)

// ReplaceImportBindingsInScopeContext replaces bindings within one complete code scope.
func (g *Graph) ReplaceImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string, bindings []graph_store.ImportBinding) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return err
	}
	canonicalPath, err := scope.NormalizeRepositoryPath(filePath)
	if err != nil {
		return err
	}
	stored := make([]graph_store.ImportBinding, len(bindings))
	for i, binding := range bindings {
		var scopeErr error
		stored[i], scopeErr = applyImportBindingScope(binding, codeScope)
		if scopeErr != nil {
			return scopeErr
		}
		if err := graph_store.ValidateImportBinding(stored[i]); err != nil {
			return err
		}
		stored[i].FilePath = canonicalPath
	}
	if err := g.registerScopeContext(ctx, codeScope); err != nil {
		return err
	}
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	key := scopedImportBindingFileKey(codeScope.ScopeID, canonicalPath)
	if len(bindings) == 0 {
		delete(g.importBindings, key)
		g.edgeMutGen.Add(1)
		return nil
	}
	g.importBindings[key] = stored
	g.edgeMutGen.Add(1)
	return ctx.Err()
}

// DrainImportBindings returns all import bindings and releases their in-memory storage.
func (g *Graph) DrainImportBindings() []graph_store.ImportBinding {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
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
		if left.BindingOrdinal != right.BindingOrdinal {
			return left.BindingOrdinal < right.BindingOrdinal
		}
		if left.LocalName != right.LocalName {
			return left.LocalName < right.LocalName
		}
		if left.ImportPath != right.ImportPath {
			return left.ImportPath < right.ImportPath
		}
		return left.ImportedName < right.ImportedName
	})
	return bindings
}
func (g *Graph) DeleteImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return err
	}
	if _, err := g.requireRegisteredScope(codeScope.ScopeID); err != nil {
		return err
	}
	canonicalPath, err := scope.NormalizeRepositoryPath(filePath)
	if err != nil {
		return err
	}
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	delete(g.importBindings, scopedImportBindingFileKey(codeScope.ScopeID, canonicalPath))
	g.edgeMutGen.Add(1)
	return ctx.Err()
}
func (g *Graph) UpsertImportBindingsInScopeContext(ctx context.Context, bindings []graph_store.ImportBinding) error {
	g.snapshotMu.RLock()
	defer g.snapshotMu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, binding := range bindings {
		binding.CandidateUnitIDs = graph_store.NormalizeImportCandidates(binding.CandidateUnitIDs)
		if err := graph_store.ValidateImportBinding(binding); err != nil {
			return err
		}
		if _, err := g.requireRegisteredScope(binding.ScopeID); err != nil {
			return err
		}
	}
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	for _, binding := range bindings {
		codeScope, err := g.requireRegisteredScope(binding.ScopeID)
		if err != nil {
			return err
		}
		binding, err = applyImportBindingScope(binding, codeScope)
		if err != nil {
			return err
		}
		canonicalPath, err := scope.NormalizeRepositoryPath(binding.FilePath)
		if err != nil {
			return err
		}
		binding.FilePath = canonicalPath
		key := scopedImportBindingFileKey(binding.ScopeID, binding.FilePath)
		current := g.importBindings[key]
		updated := false
		for i := range current {
			if current[i].ProjectID == binding.ProjectID && current[i].StartLine == binding.StartLine && current[i].StartCol == binding.StartCol && current[i].BindingOrdinal == binding.BindingOrdinal {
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
	if len(bindings) > 0 {
		g.edgeMutGen.Add(1)
	}
	return ctx.Err()
}
func (g *Graph) FindImportBindingInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath, localName string) (graph_store.ImportBinding, bool, error) {
	bindings, err := g.ListImportBindingsInScopeContext(ctx, codeScope, filePath)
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
func (g *Graph) ListImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope, filePath string) ([]graph_store.ImportBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, err
	}
	if _, err := g.requireRegisteredScope(codeScope.ScopeID); err != nil {
		return nil, err
	}
	canonicalPath, err := scope.NormalizeRepositoryPath(filePath)
	if err != nil {
		return nil, err
	}
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	bindings := append([]graph_store.ImportBinding(nil), g.importBindings[scopedImportBindingFileKey(codeScope.ScopeID, canonicalPath)]...)
	sort.Slice(bindings, func(i, j int) bool { return importBindingLess(bindings[i], bindings[j]) })
	return bindings, ctx.Err()
}
func importBindingLess(left, right graph_store.ImportBinding) bool {
	if importBindingPriority(left.ResolutionSource) != importBindingPriority(right.ResolutionSource) {
		return importBindingPriority(left.ResolutionSource) < importBindingPriority(right.ResolutionSource)
	}
	if left.StartLine != right.StartLine {
		return left.StartLine < right.StartLine
	}
	if left.StartCol != right.StartCol {
		return left.StartCol < right.StartCol
	}
	if left.BindingOrdinal != right.BindingOrdinal {
		return left.BindingOrdinal < right.BindingOrdinal
	}
	if left.LocalName != right.LocalName {
		return left.LocalName < right.LocalName
	}
	if left.ImportPath != right.ImportPath {
		return left.ImportPath < right.ImportPath
	}
	return left.ImportedName < right.ImportedName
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
func scopedImportBindingFileKey(scopeID, filePath string) string {
	return "scope:" + scopeID + "\x00" + filePath
}
func applyImportBindingScope(binding graph_store.ImportBinding, codeScope scope.CodeScope) (graph_store.ImportBinding, error) {
	binding.CandidateUnitIDs = graph_store.NormalizeImportCandidates(binding.CandidateUnitIDs)
	for _, pair := range []struct{ name, actual, expected string }{
		{"workspace ID", binding.WorkspaceID, codeScope.WorkspaceID},
		{"repo prefix", binding.RepoPrefix, codeScope.RepoPrefix},
		{"scope ID", binding.ScopeID, codeScope.ScopeID},
		{"project ID", binding.ProjectID, codeScope.ProjectID},
	} {
		if pair.actual != "" && pair.actual != pair.expected {
			return graph_store.ImportBinding{}, fmt.Errorf("import binding: %s does not match code scope", pair.name)
		}
	}
	binding.WorkspaceID = codeScope.WorkspaceID
	binding.ScopeID = codeScope.ScopeID
	binding.RepoPrefix = codeScope.RepoPrefix
	binding.ProjectID = codeScope.ProjectID
	return binding, nil
}
func (g *Graph) deleteImportBindingsForScopes(scopeIDs map[string]struct{}) {
	g.importBindingsMu.Lock()
	defer g.importBindingsMu.Unlock()
	for key, bindings := range g.importBindings {
		kept := bindings[:0]
		for _, binding := range bindings {
			if binding.ResolutionSource == basetypes.ImportBindingSourceUserConfig {
				kept = append(kept, binding)
				continue
			}
			if hasScope(scopeIDs, binding.ScopeID) {
				continue
			}
			kept = append(kept, binding)
		}
		if len(kept) == 0 {
			delete(g.importBindings, key)
		} else {
			g.importBindings[key] = kept
		}
	}
}
