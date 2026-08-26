package resolver

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type importedSymbol struct {
	name         string
	importPath   string
	moduleClass  basetypes.ModuleClass
	targetFileID string
}

func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.ContextReader) error {
	add := func(callerFile, dir string) {
		callerFile = canonicalGraphPath(callerFile)
		dir = canonicalGraphPath(dir)
		if callerFile == "" || dir == "" {
			return
		}
		dir = canonicalGraphPath(filepath.Clean(dir))
		set := ctx.reachableDirsByFile[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			ctx.reachableDirsByFile[callerFile] = set
		}
		set[dir] = struct{}{}
	}

	nodes, err := graph_store.ReadNodesByKindStrict(ctx.context, g, basetypes.KindFile)
	if err != nil {
		return err
	}
	for n := range nodes {
		if n.FilePath != "" {
			add(n.FilePath, canonicalGraphDir(n.FilePath))
		}
		if n == nil || n.FilePath == "" || n.ScopeID == "" {
			continue
		}
		reader, ok := g.(graph_store.ScopedImportBindingReader)
		if !ok {
			continue
		}
		bindings, err := reader.ListImportBindingsInScopeContext(ctx.context, scope.CodeScope{WorkspaceID: n.WorkspaceID, RepoPrefix: n.RepoPrefix, ProjectID: n.ProjectID, ScopeID: n.ScopeID}, n.FilePath)
		if err != nil {
			return err
		}
		if len(bindings) > 0 {
			for _, binding := range bindings {
				ctx.persistedImportFiles[importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}] = struct{}{}
			}
			ctx.addPersistedImportBindings(bindings)
		}
	}

	edges, err := graph_store.ReadEdgesByKindStrict(ctx.context, g, basetypes.EdgeImports)
	if err != nil {
		return err
	}
	for e := range edges {
		ctx.addImportAlias(e)
		if e.To == "" {
			continue
		}
		if e.ResolutionState == basetypes.ResolutionMissing {
			if modulePath := parseModulePath(e.To); modulePath != "" {
				ctx.addReachableImportDir(e.SourceFile, modulePath, add)
			}
			continue
		}
		modulePath, err := localImportModulePath(ctx.context, g, e)
		if err != nil {
			return err
		}
		if modulePath != "" {
			if files := ctx.dirIndex[modulePath]; len(files) > 0 {
				add(e.SourceFile, canonicalGraphDir(files[0].FilePath))
			}
			continue
		}
		importPath, ok := parseImportTarget(e.To)
		if !ok {
			if basetypes.IsExternalEdge(e) {
				continue
			}
			n, err := graph_store.ReadNodeStrict(ctx.context, g, e.To)
			if err != nil {
				return err
			}
			if n != nil && n.Kind == basetypes.KindFile {
				add(e.SourceFile, canonicalGraphDir(n.FilePath))
			}
			continue
		}
		var importedDir string
		if files := ctx.dirIndex[importPath]; len(files) > 0 {
			importedDir = canonicalGraphDir(files[0].FilePath)
		} else if last := lastPathComp(importPath); last != "" {
			if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
				importedDir = canonicalGraphDir(files[0].FilePath)
			}
		}
		if importedDir != "" {
			add(e.SourceFile, importedDir)
		}
	}
	return nil
}

func (ctx *ResolverContext) addReachableImportDir(sourceFile, importPath string, add func(string, string)) {
	if files := ctx.dirIndex[canonicalGraphPath(importPath)]; len(files) > 0 {
		add(sourceFile, canonicalGraphDir(files[0].FilePath))
		return
	}
	if last := lastPathComp(canonicalGraphPath(importPath)); last != "" {
		if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
			add(sourceFile, canonicalGraphDir(files[0].FilePath))
		}
	}
}

// addImportAlias records the mapping from file-level import aliases to original symbol names.
func (ctx *ResolverContext) addImportAlias(edge *basetypes.Edge) {
	if edge == nil || edge.SourceFile == "" {
		return
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if _, persisted := ctx.persistedImportFiles[key]; persisted {
		ctx.attachPersistedImportTarget(edge)
	}
	if edge.Meta == nil && edge.Alias == "" {
		return
	}
	var importPath string
	if edge.Meta != nil {
		importPath, _ = edge.Meta[basetypes.MetaImportPath].(string)
		if importPath == "" {
			importPath, _ = edge.Meta[basetypes.MetaPath].(string)
		}
	}
	if importPath == "" {
		importPath = basetypes.ParseUnifiedNodeID(edge.To).PkgName
	}
	alias := edge.Alias
	if alias == "" {
		// Go's default package alias is the final import-path component. Keep
		// this binding so a local package named like a standard package (for
		// example ./handler/unsafe) is not classified by alias alone.
		alias = lastPathComp(canonicalGraphPath(importPath))
	}
	if alias == "" {
		return
	}
	var importedName string
	if edge.Meta != nil {
		importedName, _ = edge.Meta[basetypes.MetaImportedName].(string)
	}
	if importedName == "" {
		importedName = alias
	}
	aliases := ctx.importAliasesByFile[key]
	if aliases == nil {
		aliases = make(map[string]importedSymbol)
		ctx.importAliasesByFile[key] = aliases
	}
	aliases[alias] = importedSymbol{
		name:         importedName,
		importPath:   importPath,
		moduleClass:  edge.TargetModuleClass,
		targetFileID: edge.To,
	}
}

// attachPersistedImportTarget enriches a structured binding with the concrete
// import edge target when the graph already resolved the module/file endpoint.
// The persisted side table deliberately stores no unstable target node ID.
func (ctx *ResolverContext) attachPersistedImportTarget(edge *basetypes.Edge) {
	if edge == nil || edge.SourceFile == "" {
		return
	}
	importPath := basetypes.ParseUnifiedNodeID(edge.To).PkgName
	if edge.Meta != nil {
		if value, ok := edge.Meta[basetypes.MetaImportPath].(string); ok && value != "" {
			importPath = value
		}
	}
	alias := edge.Alias
	if alias == "" {
		alias = lastPathComp(canonicalGraphPath(importPath))
	}
	if alias == "" {
		return
	}
	key := ctx.importBindingFileKeyForEdge(edge)
	if binding, ok := ctx.importAliasesByFile[key][alias]; ok {
		binding.targetFileID = edge.To
		ctx.importAliasesByFile[key][alias] = binding
	}
}

// addPersistedImportBindings records structured bindings materialized by the indexer.
func (ctx *ResolverContext) addPersistedImportBindings(bindings []graph_store.ImportBinding) {
	for _, binding := range bindings {
		if binding.LocalName == "" || binding.ImportPath == "" {
			continue
		}
		key := importBindingFileKey{scopeID: binding.ScopeID, filePath: canonicalGraphPath(binding.FilePath)}
		aliases := ctx.importAliasesByFile[key]
		if aliases == nil {
			aliases = make(map[string]importedSymbol)
			ctx.importAliasesByFile[key] = aliases
		}
		if _, exists := aliases[binding.LocalName]; exists {
			continue
		}
		moduleClass := binding.ModuleClass
		if moduleClass == basetypes.ModuleUnknown {
			moduleClass = basetypes.ModuleDependency
			if strings.HasPrefix(binding.ImportPath, ".") || strings.HasPrefix(binding.ImportPath, "/") {
				moduleClass = basetypes.ModuleLocalProject
			}
		}
		aliases[binding.LocalName] = importedSymbol{name: binding.ImportedName, importPath: binding.ImportPath, moduleClass: moduleClass}
	}
}

// importedSymbol returns the original symbol and target file corresponding to a file-level import alias.
func (ctx *ResolverContext) importedSymbol(filePath, name string) (importedSymbol, bool) {
	path := canonicalGraphPath(filePath)
	var found importedSymbol
	foundCount := 0
	for key, aliases := range ctx.importAliasesByFile {
		if key.filePath != path {
			continue
		}
		if imported, ok := aliases[name]; ok {
			found = imported
			foundCount++
		}
	}
	return found, foundCount == 1
}

func (ctx *ResolverContext) importedSymbolForEdge(edge *basetypes.Edge, name string) (importedSymbol, bool) {
	if edge == nil {
		return importedSymbol{}, false
	}
	if imported, ok := ctx.importAliasesByFile[ctx.importBindingFileKeyForEdge(edge)][name]; ok {
		return imported, true
	}
	return ctx.importedSymbolFromImportEdges(edge, name)
}

// importedSymbolFromImportEdges recovers exact alias metadata when a backend has not persisted its binding side table.
func (ctx *ResolverContext) importedSymbolFromImportEdges(edge *basetypes.Edge, alias string) (importedSymbol, bool) {
	if ctx == nil || edge == nil || alias == "" {
		return importedSymbol{}, false
	}
	wantKey := ctx.importBindingFileKeyForEdge(edge)
	for _, candidate := range ctx.edges {
		if candidate == nil || candidate.Kind != basetypes.EdgeImports ||
			canonicalGraphPath(candidate.SourceFile) != wantKey.filePath ||
			ctx.importBindingFileKeyForEdge(candidate).scopeID != wantKey.scopeID {
			continue
		}
		importPath := ""
		if candidate.Meta != nil {
			importPath, _ = candidate.Meta[basetypes.MetaImportPath].(string)
			if importPath == "" {
				importPath, _ = candidate.Meta[basetypes.MetaPath].(string)
			}
		}
		if importPath == "" {
			importPath = basetypes.ParseUnifiedNodeID(candidate.To).PkgName
		}
		candidateAlias := candidate.Alias
		if candidateAlias == "" {
			candidateAlias = lastPathComp(canonicalGraphPath(importPath))
		}
		if candidateAlias != alias || importPath == "" {
			continue
		}
		return importedSymbol{
			name:         importName(candidate, candidateAlias),
			importPath:   importPath,
			moduleClass:  candidate.TargetModuleClass,
			targetFileID: candidate.To,
		}, true
	}
	return importedSymbol{}, false
}

// importName returns the imported symbol name recorded on an import edge.
func importName(edge *basetypes.Edge, fallback string) string {
	if edge != nil && edge.Meta != nil {
		if name, ok := edge.Meta[basetypes.MetaImportedName].(string); ok && name != "" {
			return name
		}
	}
	return fallback
}

func (ctx *ResolverContext) importBindingFileKeyForEdge(edge *basetypes.Edge) importBindingFileKey {
	if edge == nil {
		return importBindingFileKey{}
	}
	key := importBindingFileKey{filePath: canonicalGraphPath(edge.SourceFile)}
	if node := ctx.nodeByID[edge.From]; node != nil {
		key.scopeID = node.ScopeID
		if key.filePath == "" {
			key.filePath = canonicalGraphPath(node.FilePath)
		}
	}
	return key
}

// localImportModulePath returns the package path of a local import module.
func localImportModulePath(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge) (string, error) {
	if edge == nil || basetypes.IsExternalEdge(edge) {
		return "", nil
	}
	target, err := graph_store.ReadNodeStrict(ctx, g, edge.To)
	if err != nil {
		return "", err
	}
	if target == nil || target.Kind != basetypes.KindModule {
		return "", nil
	}
	return canonicalGraphPath(target.PkgName), nil
}

func (ctx *ResolverContext) findFilesByLastDirComp(last string) []*basetypes.Node {
	var out []*basetypes.Node
	for dir, nodes := range ctx.dirIndex {
		if lastPathComp(dir) == last {
			out = append(out, nodes...)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return resolverNodeKey(out[i]) < resolverNodeKey(out[j])
	})
	return out
}

func lastPathComp(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

func extractModulePath(id string) string {
	tn := basetypes.ParseUnifiedNodeID(id)
	if tn.NodeKind == basetypes.KindModule && tn.PkgName != "" {
		return tn.PkgName
	}
	return parseModulePath(id)
}
