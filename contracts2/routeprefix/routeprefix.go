// Package routeprefix 提供路由前缀处理功能。
package routeprefix

import (
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/basetypes"
)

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
			// 更新 ID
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
	prefix := filepath.Dir(paths[0])
	for _, p := range paths[1:] {
		dir := filepath.Dir(p)
		for !strings.HasPrefix(dir, prefix) && prefix != "" {
			prefix = filepath.Dir(prefix)
		}
	}
	return prefix
}

// ResolveRelativePath 解析相对路径。
func ResolveRelativePath(basePath, relPath string) string {
	baseDir := filepath.Dir(basePath)
	return filepath.ToSlash(filepath.Join(baseDir, relPath))
}

// Ensure basetypes is referenced
var _ = basetypes.KindContract
