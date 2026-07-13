// Package routeprefix 提供路由前缀处理功能。
package routeprefix

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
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

// ApplyPrefix 对所有契约应用路由前缀。
func ApplyPrefix(contracts []contracts2.Contract, prefix string) []contracts2.Contract {
	if prefix == "" {
		return contracts
	}
	for i := range contracts {
		if path, ok := contracts[i].Meta["path"].(string); ok {
			contracts[i].Meta["path"] = JoinPrefix(prefix, path)
			if method, ok := contracts[i].Meta["method"].(string); ok {
				contracts[i].ID = contracts2.MakeContractID(contracts[i].Type, method+" "+contracts[i].Meta["path"].(string), method, "", contracts[i].Meta["path"].(string))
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
func JoinRouterPrefixes(reg *contracts2.Registry, scanFiles []string, srcFor func(filePath string) []byte) {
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
func applyPrefixesToFile(reg *contracts2.Registry, filePath string, prefixes []RouterPrefix) {
	contracts := reg.ByFile(filePath)
	if len(contracts) == 0 {
		return
	}
	for i := range contracts {
		applyPrefixesToContract(reg, contracts[i], prefixes)
	}
}

// applyPrefixesToContract 对单个契约依次应用所有前缀并回写注册表。
func applyPrefixesToContract(reg *contracts2.Registry, c contracts2.Contract, prefixes []RouterPrefix) {
	originalID := c.ID
	path := ""
	if p, ok := c.Meta["path"].(string); ok {
		path = p
	}
	if path == "" {
		return
	}
	for _, prefix := range prefixes {
		path = JoinPrefix(normalizePrefix(prefix.Prefix), path)
	}
	if path == c.Meta["path"] {
		return
	}
	c.Meta = cloneMeta(c.Meta)
	c.Meta["path"] = path
	if method, ok := c.Meta["method"].(string); ok {
		c.ID = contracts2.MakeContractID(c.Type, method+" "+path, method, "", path)
	}
	reg.ReplaceByID(originalID, []contracts2.Contract{c})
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
