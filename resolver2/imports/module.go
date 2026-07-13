// Package imports 提供跨生态的 import 归因与模块解析。
//
// module.go 将 Python 和 Dart 生态的未归属 import 边（ext::* 占位符）
// 重新指向物化的 KindModule 节点，并发出 EdgeDependsOnModule 边。
package imports

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/pkg/stdlib"
	"github.com/winezer0/parser/basetypes"
)

// AttributeNonGoModuleImports runs as a serial post-pass at the end of
// ResolveAll. It walks every EdgeImports edge that ended up pointing at
// an `ext::*` stub (i.e. resolveImport found no matching package in the
// graph and no go.mod-derived dep contract — typical for Python and Dart
// imports today), and for those whose caller file lives in an ecosystem
// we know how to attribute, rewrites the edge target onto a materialised
// KindModule node and emits a matching EdgeDependsOnModule.
//
// This mirrors the goanalysis externals pass for Go without requiring
// CGO type-checker output: text-based attribution maps each import URI
// to a top-level module ID per ecosystem (`module::pypi:<top>` for
// Python, `module::pub:<pkg>` for Dart; stdlib variants for the curated
// builtins). False negatives (modules left as `ext::*`) are tolerated;
// false positives would corrupt the module graph and are guarded against
// by the per-ecosystem mapping refusing relative paths and ambiguous
// shapes.
//
// Idempotent: every (file, module) pair is short-circuited via a
// per-pass set so a second invocation in the same ResolveAll burst emits
// no duplicate EdgeDependsOnModule edges.
//
// Returns the number of EdgeImports edges rewritten.
func AttributeNonGoModuleImports(g graph_store.Store) int {
	if g == nil {
		return 0
	}
	// Python/Dart-only attribution (nonGoImportToModuleID handles exactly
	// those two ecosystems). Skip the EdgeImports scan when the graph has
	// neither language.
	if !storeHasLanguage(g, "python") && !storeHasLanguage(g, "dart") {
		return 0
	}
	fileLang := collectFileLanguages(g)
	type pendingEdge struct {
		edge     *basetypes.Edge
		oldTo    string
		moduleID string
	}
	var rewrites []pendingEdge
	moduleSeeds := map[string]moduleSeed{}
	dependsSeen := map[string]map[string]struct{}{} // fileID → set of moduleIDs

	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		importPath := extractImportPath(e.To)
		if importPath == "" {
			continue
		}
		lang, ok := fileLang[e.From]
		if !ok {
			continue
		}
		moduleID, mlang, ok := nonGoImportToModuleID(lang, importPath)
		if !ok {
			continue
		}
		rewrites = append(rewrites, pendingEdge{
			edge:     e,
			oldTo:    e.To,
			moduleID: moduleID,
		})
		moduleSeeds[moduleID] = moduleSeed{
			id:       moduleID,
			language: mlang,
			path:     importPath,
		}
	}

	if len(rewrites) == 0 {
		return 0
	}

	// Materialise module nodes first; later loops assume the node exists
	// when we add EdgeDependsOnModule. Batch the presence check via
	// GetNodesByIDs so disk backends do one indexed SELECT IN (...)
	// instead of one per-seed GetNode.
	seedIDs := make([]string, 0, len(moduleSeeds))
	for id := range moduleSeeds {
		seedIDs = append(seedIDs, id)
	}
	existing := g.GetNodesByIDs(seedIDs)
	for _, seed := range moduleSeeds {
		if _, ok := existing[seed.id]; ok {
			continue
		}
		g.AddNode(buildNonGoModuleNode(seed))
	}

	// Pre-build a set of every (fileID, moduleID) pair the graph already
	// has an EdgeDependsOnModule edge for. One EdgesByKind scan is an
	// indexed range read on every backend, plus a Go-side map build that
	// turns the per-rewrite check into a constant-time lookup.
	existingDepends := make(map[string]map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeDependsOnModule) {
		set := existingDepends[e.From]
		if set == nil {
			set = make(map[string]struct{})
			existingDepends[e.From] = set
		}
		set[e.To] = struct{}{}
	}

	// Rewrite each EdgeImports target and collect the re-bucket jobs into
	// one batch so disk backends commit in chunks rather than once per
	// import rewrite.
	rewriteCount := 0
	reindexBatch := make([]graph_store.EdgeReindex, 0, len(rewrites))
	for _, p := range rewrites {
		p.edge.To = p.moduleID
		p.edge.Origin = basetypes.OriginASTResolved
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: p.edge, OldTo: p.oldTo})
		rewriteCount++

		set, ok := dependsSeen[p.edge.From]
		if !ok {
			set = map[string]struct{}{}
			dependsSeen[p.edge.From] = set
		}
		if _, dup := set[p.moduleID]; dup {
			continue
		}
		set[p.moduleID] = struct{}{}
		// Avoid emitting a duplicate EdgeDependsOnModule when an earlier
		// pass already wired one (e.g. cold + warm indexing of the same
		// file). Constant-time map lookup against the pre-built
		// existingDepends index.
		if existing, ok := existingDepends[p.edge.From]; ok {
			if _, dup := existing[p.moduleID]; dup {
				continue
			}
		}
		g.AddEdge(&basetypes.Edge{
			From:            p.edge.From,
			To:              p.moduleID,
			Kind:            basetypes.EdgeDependsOnModule,
			SourceFile:      p.edge.SourceFile,
			Line:            p.edge.Line,
			Confidence:      1.0,
			ConfidenceLabel: "EXTRACTED",
			Origin:          basetypes.OriginASTResolved,
		})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return rewriteCount
}

// nonGoImportToModuleID maps a (language, importPath) pair to its
// canonical KindModule ID. The second return value is the module's own
// language tag (used at materialisation time so a stdlib module claims
// the same language as the consuming file).
//
// Returns ok=false for ecosystems we don't yet attribute (everything
// outside Python/Dart) and for shapes we can't disambiguate (Dart
// relative imports, Python relative imports). These flow through
// unchanged as `ext::*` — a future pass can attribute them once we wire
// pyproject/pubspec parsing.
func nonGoImportToModuleID(language, importPath string) (string, string, bool) {
	importPath = strings.TrimSpace(importPath)
	if importPath == "" {
		return "", "", false
	}
	switch language {
	case "python":
		return pythonImportToModuleID(importPath)
	case "dart":
		return dartImportToModuleID(importPath)
	}
	return "", "", false
}

func pythonImportToModuleID(path string) (string, string, bool) {
	if strings.HasPrefix(path, ".") {
		// Relative import — attributable only with knowledge of the
		// package layout, which we don't have here.
		return "", "", false
	}
	if strings.Contains(path, "/") {
		// File-path stem from a project-rooted relative import (emitted
		// by emitImportFromRelative). The relative-import resolver pass
		// owns these; landing them on a pypi module would invent a
		// phantom package named after the repo's directory layout.
		return "", "", false
	}
	top := path
	if i := strings.Index(path, "."); i > 0 {
		top = path[:i]
	}
	if top == "" {
		return "", "", false
	}
	if stdlib.IsStdLib("python", top) {
		return "module::python:std::" + top, "python", true
	}
	return "module::pypi:" + top, "python", true
}

func dartImportToModuleID(path string) (string, string, bool) {
	switch {
	case strings.HasPrefix(path, "dart:"):
		name := strings.TrimPrefix(path, "dart:")
		if name == "" {
			return "", "", false
		}
		return "module::dart:std::" + name, "dart", true
	case strings.HasPrefix(path, "package:"):
		rest := strings.TrimPrefix(path, "package:")
		pkg := rest
		if i := strings.Index(rest, "/"); i > 0 {
			pkg = rest[:i]
		}
		if pkg == "" {
			return "", "", false
		}
		return "module::pub:" + pkg, "dart", true
	}
	return "", "", false
}

// buildNonGoModuleNode shapes the KindModule for the attribution pass.
// The Meta block carries the original import path so downstream
// consumers can recover it without re-parsing the ID.
func buildNonGoModuleNode(seed moduleSeed) *basetypes.Node {
	ecosystem := "pypi"
	role := "external"
	switch {
	case strings.HasPrefix(seed.id, "module::python:std"):
		ecosystem = "python:stdlib"
		role = "stdlib"
	case strings.HasPrefix(seed.id, "module::pypi:"):
		ecosystem = "pypi"
	case strings.HasPrefix(seed.id, "module::dart:std"):
		ecosystem = "dart:stdlib"
		role = "stdlib"
	case strings.HasPrefix(seed.id, "module::pub:"):
		ecosystem = "pub"
	}
	return &basetypes.Node{
		ID:       seed.id,
		Kind:     basetypes.KindModule,
		Name:     seed.path,
		Language: seed.language,
		Meta: map[string]any{
			"ecosystem":   ecosystem,
			"role":        role,
			"import_path": seed.path,
		},
	}
}

// moduleSeed is unique per moduleID; later edges with the same module
// reuse the seed.
type moduleSeed struct {
	id       string
	language string
	path     string
}

// extractImportPath extracts the import path from a unified-format edge
// target.
func extractImportPath(to string) string {
	tn := basetypes.ParseUnifiedNodeID(to)
	if tn.Source != "" {
		return tn.PkgName
	}
	return ""
}

// storeHasLanguage checks whether the store contains any node of the
// given language.
func storeHasLanguage(g graph_store.Store, lang string) bool {
	if hl, ok := g.(interface{ HasLanguage(string) bool }); ok {
		return hl.HasLanguage(lang)
	}
	return true
}
