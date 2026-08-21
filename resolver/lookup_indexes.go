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
	source       string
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
			file := canonicalGraphPath(n.FilePath)
			ctx.persistedImportFiles[file] = struct{}{}
			ctx.addPersistedImportBindings(file, bindings)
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
		if e.Source == basetypes.SourceMiss {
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
			if basetypes.IsExternalSource(e.Source) {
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
	if _, persisted := ctx.persistedImportFiles[canonicalGraphPath(edge.SourceFile)]; persisted {
		ctx.attachPersistedImportTarget(edge)
		return
	}
	if edge.Meta == nil && edge.Alias == "" {
		return
	}
	var importPath string
	if edge.Meta != nil {
		importPath, _ = edge.Meta[basetypes.MetaImportPath].(string)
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
	aliases := ctx.importAliasesByFile[canonicalGraphPath(edge.SourceFile)]
	if aliases == nil {
		aliases = make(map[string]importedSymbol)
		ctx.importAliasesByFile[canonicalGraphPath(edge.SourceFile)] = aliases
	}
	aliases[alias] = importedSymbol{
		name:         importedName,
		importPath:   importPath,
		source:       edge.Source,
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
	file := canonicalGraphPath(edge.SourceFile)
	if binding, ok := ctx.importAliasesByFile[file][alias]; ok {
		binding.targetFileID = edge.To
		ctx.importAliasesByFile[file][alias] = binding
	}
}

// addPersistedImportBindings records structured bindings materialized by the indexer.
func (ctx *ResolverContext) addPersistedImportBindings(filePath string, bindings []graph_store.ImportBinding) {
	filePath = canonicalGraphPath(filePath)
	aliases := ctx.importAliasesByFile[filePath]
	if aliases == nil {
		aliases = make(map[string]importedSymbol)
		ctx.importAliasesByFile[filePath] = aliases
	}
	for _, binding := range bindings {
		if binding.LocalName == "" || binding.ImportPath == "" {
			continue
		}
		source := basetypes.SourceDep
		if strings.HasPrefix(binding.ImportPath, ".") || strings.HasPrefix(binding.ImportPath, "/") {
			source = basetypes.SourceLocal
		}
		aliases[binding.LocalName] = importedSymbol{name: binding.ImportedName, importPath: binding.ImportPath, source: source}
	}
}

// importedSymbol returns the original symbol and target file corresponding to a file-level import alias.
func (ctx *ResolverContext) importedSymbol(filePath, name string) (importedSymbol, bool) {
	imported, ok := ctx.importAliasesByFile[canonicalGraphPath(filePath)][name]
	return imported, ok
}

// localImportModulePath returns the package path of a local import module.
func localImportModulePath(ctx context.Context, g graph_store.ContextReader, edge *basetypes.Edge) (string, error) {
	if edge == nil || basetypes.IsExternalSource(edge.Source) {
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
