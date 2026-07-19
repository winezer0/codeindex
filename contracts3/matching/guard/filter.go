package guard

import (
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

// ShouldFilter 判断单个契约是否应被过滤（其 path 不是 HTTP 路由）。
func ShouldFilter(c contracts3.Contract) bool {
	path, ok := c.Meta[basetypes.MetaPath].(string)
	if !ok {
		return false
	}
	return !IsHTTPPath(path)
}

// FilterHTTPPaths 从契约切片中过滤掉非 HTTP 路径的契约。
// 仅处理 Meta[basetypes.MetaPath] 存在的契约，返回被过滤掉的契约数量。
func FilterHTTPPaths(contracts []contracts3.Contract) (kept []contracts3.Contract, removed int) {
	kept = make([]contracts3.Contract, 0, len(contracts))
	for _, c := range contracts {
		if ShouldFilter(c) {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	return kept, removed
}
