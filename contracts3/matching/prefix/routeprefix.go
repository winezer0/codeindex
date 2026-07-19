// Package routeprefix 提供路由前缀处理功能。
package prefix

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

// normalizePrefix 确保路由前缀以 '/' 开头。
func normalizePrefix(prefix string) string {
	prefix = strings.TrimSuffix(prefix, "/")
	if prefix == "" {
		return ""
	}
	if !strings.HasPrefix(prefix, "/") {
		return "/" + prefix
	}
	return prefix
}

// JoinPrefix 将路由前缀与路径拼接。
func JoinPrefix(prefix, path string) string {
	prefix = strings.TrimSuffix(prefix, "/")
	path = strings.TrimPrefix(path, "/")
	if prefix == "" {
		return "/" + path
	}
	return prefix + "/" + path
}

// ApplyPrefix 对所有契约应用路由前缀（使用 canonical 路径）。
func ApplyPrefix(contracts []contracts3.Contract, prefix string) []contracts3.Contract {
	if prefix == "" {
		return contracts
	}
	for i := range contracts {
		if oldPath, ok := contracts[i].Meta[basetypes.MetaPath].(string); ok {
			newPath := JoinPrefix(prefix, oldPath)
			contracts[i].Meta[basetypes.MetaPath] = newPath
			if method, ok := contracts[i].Meta[basetypes.MetaMethod].(string); ok {
				cid, _, _ := contracts3.MakeHTTPContractID(method, newPath)
				contracts[i].ID = cid
			}
		}
	}
	return contracts
}

// DetectCommonPrefix 从文件路径列表检测共同前缀。
func DetectCommonPrefix(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	prefix := filepath.ToSlash(filepath.Dir(paths[0]))
	for _, p := range paths[1:] {
		dir := filepath.ToSlash(filepath.Dir(p))
		for !strings.HasPrefix(dir, prefix) && prefix != "" {
			prefix = filepath.ToSlash(filepath.Dir(prefix))
		}
	}
	return prefix
}

// ResolveRelativePath 解析相对路径。
func ResolveRelativePath(basePath, relPath string) string {
	baseDir := filepath.Dir(basePath)
	return filepath.ToSlash(filepath.Join(baseDir, relPath))
}

// JoinRouterPrefixes 分析源文件中的路由器前缀声明，更新契约的路径元数据。
func JoinRouterPrefixes(reg *contracts3.Registry, scanFiles []string, srcFor func(filePath string) []byte) {
	if reg == nil || srcFor == nil {
		return
	}
	detectors := DefaultDetectors()
	for _, filePath := range scanFiles {
		src := srcFor(filePath)
		if len(src) == 0 {
			continue
		}
		prefixes := detectForFile(detectors, filePath, src)
		if len(prefixes) == 0 {
			continue
		}
		applyPrefixesToFile(reg, filePath, prefixes)
	}
}

// applyPrefixesToFile 将检测到的前缀应用到指定文件的全部契约。
func applyPrefixesToFile(reg *contracts3.Registry, filePath string, prefixes []RouterPrefix) {
	contracts := reg.ByFile(filePath)
	if len(contracts) == 0 {
		return
	}
	for i := range contracts {
		applyPrefixesToContract(reg, contracts[i], prefixes)
	}
}

// applyPrefixesToContract 对单个契约依次应用所有前缀并回写注册表。
func applyPrefixesToContract(reg *contracts3.Registry, c contracts3.Contract, prefixes []RouterPrefix) {
	originalID := c.ID
	path := ""
	if p, ok := c.Meta[basetypes.MetaPath].(string); ok {
		path = p
	}
	if path == "" {
		return
	}
	for _, prefix := range prefixes {
		path = JoinPrefix(normalizePrefix(prefix.Prefix), path)
	}
	if path == c.Meta[basetypes.MetaPath] {
		return
	}
	c.Meta = cloneMeta(c.Meta)
	c.Meta[basetypes.MetaPath] = path
	if method, ok := c.Meta[basetypes.MetaMethod].(string); ok {
		c.ID = contracts3.MakeContractID(c.Type, method+" "+path, method, "", path)
	}
	reg.ReplaceByID(originalID, []contracts3.Contract{c})
}

// cloneMeta 深拷贝 Meta map。
func cloneMeta(meta map[string]any) map[string]any {
	if meta == nil {
		return nil
	}
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		out[k] = v
	}
	return out
}

// Ensure basetypes is referenced
var _ = basetypes.KindContract
