package resolver

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type importedSymbol struct {
	name         string
	importPath   string
	source       string
	targetFileID string
}

func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.Store) error {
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

	nodes, err := graph_store.ReadNodesByKindStrict(ctx.runContext(), g, basetypes.KindFile)
	if err != nil {
		return err
	}
	for n := range nodes {
		if n.FilePath != "" {
			add(n.FilePath, canonicalGraphDir(n.FilePath))
		}
	}

	edges, err := graph_store.ReadEdgesByKindStrict(ctx.runContext(), g, basetypes.EdgeImports)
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
		modulePath, err := localImportModulePath(ctx.runContext(), g, e)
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
			n, err := graph_store.ReadNodeStrict(ctx.runContext(), g, e.To)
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
	if edge == nil || edge.SourceFile == "" || edge.Meta == nil {
		return
	}
	ctx.addImportBindings(edge)
	importPath, _ := edge.Meta[basetypes.MetaImportPath].(string)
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
	importedName, _ := edge.Meta[basetypes.MetaImportedName].(string)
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

// addImportBindings records multiple binding aliases carried by the primary import edge.
func (ctx *ResolverContext) addImportBindings(edge *basetypes.Edge) {
	bindings := importBindingMap(edge.Meta[basetypes.MetaImportBindings])
	if len(bindings) == 0 {
		return
	}
	aliases := ctx.importAliasesByFile[canonicalGraphPath(edge.SourceFile)]
	if aliases == nil {
		aliases = make(map[string]importedSymbol)
		ctx.importAliasesByFile[canonicalGraphPath(edge.SourceFile)] = aliases
	}
	importPath, _ := edge.Meta[basetypes.MetaImportPath].(string)
	for alias, name := range bindings {
		aliases[alias] = importedSymbol{name: name, importPath: importPath, source: edge.Source, targetFileID: edge.To}
	}
}

// importBindingMap accommodates both in-memory values and JSON-deserialized binding maps.
func importBindingMap(value any) map[string]string {
	switch bindings := value.(type) {
	case map[string]string:
		return bindings
	case map[string]any:
		out := make(map[string]string, len(bindings))
		for alias, raw := range bindings {
			if name, ok := raw.(string); ok {
				out[alias] = name
			}
		}
		return out
	default:
		return nil
	}
}

// importedSymbol returns the original symbol and target file corresponding to a file-level import alias.
func (ctx *ResolverContext) importedSymbol(filePath, name string) (importedSymbol, bool) {
	imported, ok := ctx.importAliasesByFile[canonicalGraphPath(filePath)][name]
	return imported, ok
}

// localImportModulePath returns the package path of a local import module.
func localImportModulePath(ctx context.Context, g graph_store.Store, edge *basetypes.Edge) (string, error) {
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
