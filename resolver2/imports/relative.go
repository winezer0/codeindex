package imports

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// ResolveRelativeImports rewrites Python and Dart relative-import edges
// onto the internal KindFile node they actually reference. The Go
// resolver's resolveImport / dep-module bridge target language-agnostic
// directory paths, which never line up with Python file stems or Dart
// `..`-walking URIs; without this pass, every relative import landed as
// an `ext::*` stub and the subsequent module-attribution sweep
// either left them alone (Dart) or mis-attributed them to a phantom
// pypi package called after the first path segment (Python).
//
// Runs serially after the main resolve loop and BEFORE
// attributeNonGoModuleImports so that any edge resolved to an internal
// file no longer participates in pypi/pub attribution. Edges whose
// target file is not in the graph stay as `ext::*` so the
// module-attribution pass can decide what to do with them.
func ResolveRelativeImports(g graph_store.Store) {
	// Python/Dart relative-import resolution only; skip the File-node +
	// edge walk when the graph has neither language.
	if !HasLanguage(g, "python") && !HasLanguage(g, "dart") {
		return
	}
	fileLang := collectFileLanguages(g)
	var reindexBatch []graph_store.EdgeReindex

	// Pre-build a map of every KindFile node's ID.
	fileIDs := make(map[string]struct{}, 1024)
	for n := range g.NodesByKind(basetypes.KindFile) {
		if n != nil && n.ID != "" {
			fileIDs[n.ID] = struct{}{}
		}
	}
	resolvePython := func(stem string) string {
		if !strings.Contains(stem, "/") {
			return ""
		}
		for _, cand := range []string{stem + ".py", stem + "/__init__.py"} {
			if _, ok := fileIDs[cand]; ok {
				return cand
			}
		}
		return ""
	}
	resolveDart := func(importingFile, uri string) string {
		if uri == "" || strings.HasPrefix(uri, "dart:") || strings.HasPrefix(uri, "package:") {
			return ""
		}
		dir := ""
		if i := strings.LastIndex(importingFile, "/"); i >= 0 {
			dir = importingFile[:i]
		}
		target := JoinRelativePath(dir, uri)
		if target == "" {
			return ""
		}
		if _, ok := fileIDs[target]; ok {
			return target
		}
		return ""
	}

	// EdgesByKind pushes the "kind = imports" filter into the store;
	// disk backends only enumerate import edges instead of every
	// edge in the graph.
	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		lang, ok := fileLang[e.From]
		if !ok {
			continue
		}
		var path string
		var resolved string
		switch {
		case strings.HasPrefix(e.To, "UNRS::pyrel::"):
			// Python parser-emitted relative-import placeholder.
			// Always resolvable via internal-file lookup.
			path = strings.TrimPrefix(e.To, "UNRS::pyrel::")
			if lang == "python" {
				resolved = resolvePython(path)
			}
		default:
			// Unified format: KindImport with Origin=ext.
			tn := basetypes.ParseUnifiedNodeID(e.To)
			if tn.NodeKind != basetypes.KindImport || tn.Source != basetypes.SourceExt {
				continue
			}
			path = tn.PkgName
			if path == "" {
				continue
			}
			switch lang {
			case "python":
				resolved = resolvePython(path)
			case "dart":
				resolved = resolveDart(e.From, path)
			}
		}
		if resolved == "" {
			// pyrel:: edges that don't find an internal target are
			// downgraded to external so the module-attribution
			// pass + audits don't see the internal marker prefix.
			if strings.HasPrefix(e.To, "UNRS::pyrel::") {
				oldTo := e.To
				e.To = basetypes.ToNode{
					NodeKind:   basetypes.KindImport,
					Name:       path,
					PkgName:    path,
					Source:     basetypes.SourceExt,
					IsResolved: true,
				}.ToString()
				reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
			}
			continue
		}
		oldTo := e.To
		e.To = resolved
		e.Origin = basetypes.OriginASTResolved
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
	}
	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
}

// collectFileLanguages walks KindFile nodes once and returns
// (file ID → language) for per-edge dispatch.
func collectFileLanguages(g graph_store.Store) map[string]string {
	out := map[string]string{}
	for n := range g.NodesByKind(basetypes.KindFile) {
		out[n.ID] = n.Language
	}
	return out
}

// JoinRelativePath joins a relative URI onto a directory and collapses
// `.`/`..` segments. Returns "" when the path walks above the repo root
// (which we never want to silently fall through to an arbitrary file).
func JoinRelativePath(dir, rel string) string {
	var parts []string
	if dir != "" {
		parts = strings.Split(dir, "/")
	}
	for _, seg := range strings.Split(rel, "/") {
		switch seg {
		case "", ".":
			// noop
		case "..":
			if len(parts) == 0 {
				return ""
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "/")
}
