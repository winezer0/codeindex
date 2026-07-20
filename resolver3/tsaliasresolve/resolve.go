// Package tsaliasresolve 消费 TypeScript 路径别名上下文并解析导入目标。
package tsaliasresolve

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/precontext/tsalias"
)

// Resolve 使用别名上下文将 modulePath 解析为仓库相对路径。
func Resolve(m *tsalias.Map, modulePath string) string {
	if m == nil || modulePath == "" {
		return ""
	}
	for i := range m.Entries {
		a := &m.Entries[i]
		star, ok := matchAlias(a, modulePath)
		if !ok {
			continue
		}
		return resolveTarget(m, a, star)
	}
	return ""
}

func resolveTarget(m *tsalias.Map, a *tsalias.Alias, star string) string {
	targets := a.Targets
	if len(targets) == 0 {
		targets = []tsalias.AliasTarget{{Prefix: a.TargetPrefix, Suffix: a.TargetSuffix}}
	}
	first := ""
	for i, target := range targets {
		joined := joinTarget(m, target.Prefix+star+target.Suffix)
		stripped := stripExt(joined)
		if i == 0 {
			first = stripped
		}
		if m.RepoRoot != "" && targetExistsOnDisk(m.RepoRoot, joined) {
			return stripped
		}
	}
	return first
}

func matchAlias(a *tsalias.Alias, modulePath string) (string, bool) {
	if a.HasWildcard {
		if len(modulePath) < len(a.AliasPrefix)+len(a.AliasSuffix) {
			return "", false
		}
		if !strings.HasPrefix(modulePath, a.AliasPrefix) {
			return "", false
		}
		if !strings.HasSuffix(modulePath, a.AliasSuffix) {
			return "", false
		}
		return modulePath[len(a.AliasPrefix) : len(modulePath)-len(a.AliasSuffix)], true
	}
	if modulePath != a.AliasPrefix {
		return "", false
	}
	return "", true
}

func joinTarget(m *tsalias.Map, matched string) string {
	joined := matched
	if m.BaseURL != "" {
		joined = filepath.ToSlash(filepath.Join(m.BaseURL, matched))
	}
	if m.DirPrefix != "" {
		joined = filepath.ToSlash(filepath.Join(m.DirPrefix, joined))
	}
	return joined
}

var probeExts = []string{".ts", ".tsx", ".d.ts", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs", ".json"}

func targetExistsOnDisk(repoRoot, joined string) bool {
	base := filepath.Join(repoRoot, filepath.FromSlash(joined))
	if fileExists(base) {
		return true
	}
	for _, ext := range probeExts {
		if fileExists(base + ext) {
			return true
		}
		if fileExists(filepath.Join(base, "index"+ext)) {
			return true
		}
	}
	return false
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func stripExt(p string) string {
	switch ext := filepath.Ext(p); ext {
	case ".ts", ".tsx", ".js", ".jsx", ".mts", ".cts", ".mjs", ".cjs":
		return strings.TrimSuffix(p, ext)
	default:
		return p
	}
}
