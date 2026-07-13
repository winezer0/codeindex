package routeguard

import (
	"github.com/winezer0/codeindex/contracts2"
)

// ShouldFilter 判断单个契约是否应被过滤（其 path 不是 HTTP 路由）。
func ShouldFilter(c contracts2.Contract) bool {
	path, ok := c.Meta["path"].(string)
	if !ok {
		return false
	}
	return !IsHTTPPath(path)
}

// FilterHTTPPaths 从契约切片中过滤掉非 HTTP 路径的契约。
// 仅处理 Meta["path"] 存在的契约，返回被过滤掉的契约数量。
func FilterHTTPPaths(contracts []contracts2.Contract) (kept []contracts2.Contract, removed int) {
	kept = make([]contracts2.Contract, 0, len(contracts))
	for _, c := range contracts {
		if ShouldFilter(c) {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	return kept, removed
}
