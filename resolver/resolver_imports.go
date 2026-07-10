package resolver

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// resolveExtern handles "extern::<importPath>::<symbol>" targets produced
// by the parser when a selector call's receiver matches an import alias.
//
// Resolution order:
//  1. Look for <symbol> defined in a file whose dir matches the import
//     path — this catches cross-repo calls into another indexed tree
//     (e.g. service A calls service B's exported function).
//  2. Otherwise, keep the package-qualified target so the UI can render
//     "crosses web → encoding/json" instead of a bare em-dash. The
//     prefix chosen encodes whether the path looks stdlib-like (no dot
//     in first segment, for Go) vs a module path (dotted or vendored).
//
// Nothing is created as a graph node — these are bookkeeping strings,
// same as the existing "external::<path>" stubs for unresolved imports.
func (r *Resolver) resolveExtern(e *basetypes.Edge, spec string, stats *ResolveStats) {
	sep := strings.LastIndex(spec, "::")
	if sep < 0 {
		// Malformed — treat as unresolved so we don't leak the
		// "unresolved::extern::" prefix into the graph.
		e.To = basetypes.ToNode{
			NodeKind:   basetypes.KindImport,
			Name:       spec,
			Origin:     basetypes.OriginExt,
			IsResolved: true,
		}.ToString()
		stats.External++
		return
	}
	importPath := spec[:sep]
	symbol := spec[sep+2:]

	// Pass 1: does the symbol live in a file under this import path?
	// Reuse dirIndex populated by buildDirIndexes — no extra scan.
	// cachedFindNodesByName lands in the per-pass batch cache for
	// the common worker hot path; falls through to the store when
	// called outside ResolveAll.
	callerRepo := r.callerRepoPrefix(e)
	candidates := r.cachedFindNodesByName(symbol)
	for _, c := range candidates {
		if c.Kind != basetypes.KindFunction && c.Kind != basetypes.KindMethod && c.Kind != basetypes.KindType && c.Kind != basetypes.KindInterface {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(c.FilePath))
		crossRepo := callerRepo != "" && c.RepoPrefix != "" && c.RepoPrefix != callerRepo
		var matches bool
		if crossRepo {
			matches = dirMatchesImport(dir, importPath)
		} else {
			matches = strings.HasSuffix(dir, "/"+lastPathComponent(importPath)) || dir == importPath || strings.HasSuffix(dir, importPath)
		}
		if matches {
			e.To = c.ID
			if crossRepo {
				e.CrossRepo = true
			}
			stats.Resolved++
			return
		}
	}

	if isStdlibLike(importPath) {
		e.To = basetypes.StubID(callerRepo, basetypes.StubKindStdlib, importPath, symbol)
	} else {
		e.To = basetypes.ToNode{
			NodeKind:   basetypes.KindFunction,
			Name:       symbol,
			Package:    importPath,
			RepoPrefix: callerRepo,
			Origin:     basetypes.OriginExt,
			IsResolved: true,
		}.ToString()
	}
	stats.External++
}

// resolveImport resolves import edges to package, file, or dependency targets.
func (r *Resolver) resolveImport(e *basetypes.Edge, importPath string, stats *ResolveStats) {
	callerRepo := r.callerRepoPrefix(e)

	importPath, npmAliased := rewriteNpmAliasImport(r.npmAlias, e.SourceFile, importPath)

	node := r.cachedGetNodeByQualName(importPath)
	if node != nil {
		e.To = node.ID
		if callerRepo != "" && node.RepoPrefix != "" && node.RepoPrefix != callerRepo {
			e.CrossRepo = true
		}
		stats.Resolved++
		return
	}

	collectAll := r.workspaceMembers != nil
	var sameRepo, crossRepoNode *basetypes.Node
	var sameRepoAll []*basetypes.Node
	consider := func(n *basetypes.Node) {
		if n.Kind != basetypes.KindFile {
			return
		}
		if callerRepo == "" || n.RepoPrefix == callerRepo {
			if sameRepo == nil {
				sameRepo = n
			}
			if collectAll {
				sameRepoAll = append(sameRepoAll, n)
			}
			return
		}
		if crossRepoNode == nil && dirMatchesImport(filepath.ToSlash(filepath.Dir(n.FilePath)), importPath) {
			crossRepoNode = n
		}
	}
	stop := func() bool { return sameRepo != nil && !collectAll }
	if r.dirIndex != nil {
		for _, n := range r.dirIndex[importPath] {
			consider(n)
			if stop() {
				break
			}
		}
		if sameRepo == nil || collectAll {
			for _, n := range r.lastDirIndex[lastPathComponent(importPath)] {
				consider(n)
				if stop() {
					break
				}
			}
		}
	} else {
		for n := range r.graph.NodesByKind(basetypes.KindFile) {
			dir := filepath.ToSlash(filepath.Dir(n.FilePath))
			if strings.HasSuffix(dir, lastPathComponent(importPath)) || dir == importPath {
				consider(n)
				if stop() {
					break
				}
			}
		}
	}

	if sameRepo != nil {
		if ws := r.preferSameWorkspaceFile(e.SourceFile, sameRepoAll); ws != nil {
			sameRepo = ws
		}
		e.To = sameRepo.ID
		stats.Resolved++
		return
	}
	if crossRepoNode != nil {
		e.To = crossRepoNode.ID
		if callerRepo != "" && crossRepoNode.RepoPrefix != "" && crossRepoNode.RepoPrefix != callerRepo {
			e.CrossRepo = true
		}
		stats.Resolved++
		return
	}

	if depNode := r.lookupDepModule(callerRepo, importPath); depNode != nil {
		e.To = depNode.ID
		stats.Resolved++
		return
	}

	if npmAliased {
		if pkg := npmPackagePrefix(importPath); pkg != "" {
			if node := r.cachedGetNodeByQualName(pkg); node != nil {
				e.To = node.ID
				if callerRepo != "" && node.RepoPrefix != "" && node.RepoPrefix != callerRepo {
					e.CrossRepo = true
				}
				stats.Resolved++
				return
			}
		}
	}

	e.To = basetypes.ToNode{
		NodeKind:   basetypes.KindImport,
		Name:       importPath,
		Package:    importPath,
		Origin:     basetypes.OriginExt,
		IsResolved: true,
	}.ToString()
	stats.External++
}

// resolveTypeOrFunc resolves unresolved edges that could be either a type
// reference or a function reference.
func (r *Resolver) resolveTypeOrFunc(e *basetypes.Edge, name string, stats *ResolveStats) {
	callerRepo := r.callerRepoPrefix(e)
	candidates := r.cachedFindNodesByNameInRepo(name, callerRepo)
	if len(candidates) == 0 {
		stats.Unresolved++
		return
	}

	callerDir := filepath.ToSlash(filepath.Dir(e.SourceFile))

	for _, c := range candidates {
		if (c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface) && filepath.ToSlash(filepath.Dir(c.FilePath)) == callerDir {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	for _, c := range candidates {
		if c.Kind == basetypes.KindType || c.Kind == basetypes.KindInterface {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod {
			if filepath.ToSlash(filepath.Dir(c.FilePath)) == callerDir {
				e.To = c.ID
				stats.Resolved++
				return
			}
		}
	}
	for _, c := range candidates {
		if c.Kind == basetypes.KindFunction || c.Kind == basetypes.KindMethod {
			e.To = c.ID
			stats.Resolved++
			return
		}
	}

	stats.Unresolved++
}

// lookupDepModule returns the dep::<module> contract node whose
// module path is a prefix of importPath, scoped to the caller's repo.
func (r *Resolver) lookupDepModule(callerRepo, importPath string) *basetypes.Node {
	for _, entry := range r.depModuleIndex[callerRepo] {
		if importPath == entry.modulePath || strings.HasPrefix(importPath, entry.modulePath+"/") {
			return entry.node
		}
	}
	return nil
}
