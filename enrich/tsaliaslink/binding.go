package tsaliaslink

import (
	"path"
	"strings"

	"github.com/winezer0/codeindex/precontext/tsalias"
)

// ResolveBindingLogicalPath resolves a TypeScript or JavaScript alias to a repository-relative logical path.
func ResolveBindingLogicalPath(cache *tsalias.Cache, filePath, importPath, repoPrefix, rootPath string) string {
	if cache == nil || (filePath == "") || (importPath == "") {
		return ""
	}
	ext := strings.ToLower(path.Ext(filePath))
	if ext != ".ts" && ext != ".tsx" && ext != ".js" && ext != ".jsx" && ext != ".mjs" && ext != ".mts" {
		return ""
	}
	aliasMap, _ := cache.FindForFile(filePath, repoPrefix, rootPath)
	if aliasMap == nil {
		return ""
	}
	resolved := resolveTSModulePath(importPath, path.Dir(filePath), aliasMap, repoPrefix)
	return strings.TrimPrefix(path.Clean(resolved), "./")
}

// resolveTSModulePath resolves one module path without reading graph edges.
func resolveTSModulePath(modulePath, srcDir string, aliasMap *tsalias.Map, repoPrefix string) string {
	if modulePath == "" {
		return ""
	}
	if strings.HasPrefix(modulePath, "./") || strings.HasPrefix(modulePath, "../") {
		joined := path.Clean(path.Join(srcDir, modulePath))
		if repoPrefix != "" {
			joined = path.Join(repoPrefix, joined)
		}
		return joined
	}
	if aliasMap == nil {
		return ""
	}
	resolved := resolveAliasPath(aliasMap, modulePath)
	if resolved == "" {
		return ""
	}
	if repoPrefix != "" {
		return path.Join(repoPrefix, resolved)
	}
	return resolved
}
