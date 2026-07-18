package resolver3

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func (ctx *ResolverContext) buildReachabilityIndex(g graph_store.Store) {
	add := func(callerFile, dir string) {
		if callerFile == "" || dir == "" {
			return
		}
		set := ctx.reachableDirsByFile[callerFile]
		if set == nil {
			set = make(map[string]struct{})
			ctx.reachableDirsByFile[callerFile] = set
		}
		set[dir] = struct{}{}
	}

	for n := range g.NodesByKind(basetypes.KindFile) {
		if n.FilePath != "" {
			add(n.FilePath, filepath.Dir(n.FilePath))
		}
	}

	for e := range g.EdgesByKind(basetypes.EdgeImports) {
		if e.To == "" {
			continue
		}
		var importedDir string
		if path, ok := parseLegacyImportTarget(e.To); ok {
			if files := ctx.dirIndex[path]; len(files) > 0 {
				importedDir = filepath.Dir(files[0].FilePath)
			} else if last := lastPathComp(path); last != "" {
				if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
					importedDir = filepath.Dir(files[0].FilePath)
				}
			}
		} else if path, ok := parseImportTarget(e.To); ok {
			if files := ctx.dirIndex[path]; len(files) > 0 {
				importedDir = filepath.Dir(files[0].FilePath)
			} else if last := lastPathComp(path); last != "" {
				if files := ctx.findFilesByLastDirComp(last); len(files) > 0 {
					importedDir = filepath.Dir(files[0].FilePath)
				}
			}
		} else if !basetypes.IsExternalSource(e.Source) {
			if n := g.GetNode(e.To); n != nil && n.Kind == basetypes.KindFile {
				importedDir = filepath.Dir(n.FilePath)
			}
		}
		if importedDir != "" {
			add(e.SourceFile, importedDir)
		}
	}
}

func (ctx *ResolverContext) findFilesByLastDirComp(last string) []*basetypes.Node {
	var out []*basetypes.Node
	for dir, nodes := range ctx.dirIndex {
		if lastPathComp(dir) == last {
			out = append(out, nodes...)
		}
	}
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
