package excludes

import (
	"path/filepath"
	"strings"
)

// vendorDirNames 是表示供应商依赖或构建输出的目录名集合，在 init 时从 Builtin 派生。
// 通配符条目（如 "*.tmp"）会被丢弃 —— 它们标识的是文件而非目录树。
var vendorDirNames = func() map[string]struct{} {
	m := make(map[string]struct{}, len(Builtin))
	for _, p := range Builtin {
		if !strings.HasSuffix(p, "/") {
			continue
		}
		name := strings.TrimSuffix(p, "/")
		if strings.ContainsAny(name, "*?!/") {
			continue
		}
		m[name] = struct{}{}
	}
	return m
}()

// IsVendored 报告路径是否位于 Builtin 追踪的供应商或构建输出目录（vendor/、node_modules/、Pods/、target/、
// .venv/、...）内部。它让索引器外部的调用者（如 MCP 合约工具）也能应用相同的"非我们的代码"判断，
// 而无需滚动一个新列表。
//
// 接受以下任意格式：仓库根相对路径（"pkg/x.go"）、仓库前缀路径（"repo/pkg/x.go"）、
// 或绝对路径（"/abs/path/pkg/x.go"）。匹配是逐路径组件进行的，因为调用者可能不知道仓库根目录的位置。
func IsVendored(path string) bool {
	if path == "" {
		return false
	}
	p := filepath.ToSlash(path)
	for _, seg := range strings.Split(p, "/") {
		if _, ok := vendorDirNames[seg]; ok {
			return true
		}
	}
	return false
}
