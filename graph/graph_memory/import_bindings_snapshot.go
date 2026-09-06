package graph_memory

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

var (
	_ graph_store.ScopedImportBindingSnapshotReader = (*Graph)(nil)
	_ graph_store.ScopedImportBindingPageReader     = (*Graph)(nil)
)

// ListAllImportBindingsInScopeContext returns a stable copy of every binding
// in a project scope for reverse-dependency analysis.
func (g *Graph) ListAllImportBindingsInScopeContext(ctx context.Context, codeScope scope.CodeScope) ([]graph_store.ImportBinding, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := scope.ValidateCodeScope(codeScope); err != nil {
		return nil, err
	}
	if _, err := g.requireRegisteredScope(codeScope.ScopeID); err != nil {
		return nil, err
	}
	g.importBindingsMu.RLock()
	defer g.importBindingsMu.RUnlock()
	bindings := make([]graph_store.ImportBinding, 0)
	for _, rows := range g.importBindings {
		for _, binding := range rows {
			if binding.ScopeID == codeScope.ScopeID && binding.ProjectID == codeScope.ProjectID {
				bindings = append(bindings, binding)
			}
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].FilePath != bindings[j].FilePath {
			return bindings[i].FilePath < bindings[j].FilePath
		}
		if bindings[i].StartLine != bindings[j].StartLine {
			return bindings[i].StartLine < bindings[j].StartLine
		}
		return bindings[i].BindingOrdinal < bindings[j].BindingOrdinal
	})
	return bindings, nil
}

// ListImportBindingsPageInScopeContext returns complete bindings for one filtered file page.
func (g *Graph) ListImportBindingsPageInScopeContext(ctx context.Context, codeScope scope.CodeScope, query graph_store.ImportBindingPageQuery) (graph_store.ImportBindingPage, error) {
	if query.Limit <= 0 || query.Limit > 500 || query.Offset < 0 {
		return graph_store.ImportBindingPage{}, fmt.Errorf("import binding page: invalid limit or offset")
	}
	bindings, err := g.ListAllImportBindingsInScopeContext(ctx, codeScope)
	if err != nil {
		return graph_store.ImportBindingPage{}, err
	}
	filtered := make([]graph_store.ImportBinding, 0, len(bindings))
	files := make([]string, 0)
	seenFiles := make(map[string]struct{})
	for _, binding := range bindings {
		if !importBindingMatchesPageQuery(binding, query) {
			continue
		}
		filtered = append(filtered, binding)
		if _, exists := seenFiles[binding.FilePath]; !exists {
			seenFiles[binding.FilePath] = struct{}{}
			files = append(files, binding.FilePath)
		}
	}
	start := min(query.Offset, len(files))
	end := min(start+query.Limit, len(files))
	selected := make(map[string]struct{}, end-start)
	for _, filePath := range files[start:end] {
		selected[filePath] = struct{}{}
	}
	items := make([]graph_store.ImportBinding, 0)
	for _, binding := range filtered {
		if _, exists := selected[binding.FilePath]; exists {
			items = append(items, binding)
		}
	}
	return graph_store.ImportBindingPage{Items: items, TotalFiles: len(files), TotalBindings: len(filtered)}, ctx.Err()
}

func importBindingMatchesPageQuery(binding graph_store.ImportBinding, query graph_store.ImportBindingPageQuery) bool {
	if language := strings.TrimSpace(query.Language); language != "" && binding.Language != language {
		return false
	}
	if importPath := strings.TrimSpace(query.ImportPath); importPath != "" && !strings.Contains(binding.ImportPath, importPath) {
		return false
	}
	unitID := strings.TrimSpace(query.UnitID)
	if unitID == "" || binding.TargetUnitID == unitID {
		return true
	}
	for _, candidate := range binding.CandidateUnitIDs {
		if candidate == unitID {
			return true
		}
	}
	return false
}
