package routeguard

import (
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// ShouldFilter 判断单个契约是否应被过滤。
// 入参 c 为待检查契约；返回 true 表示 path 不是 HTTP 路由。
func ShouldFilter(c model.Contract) bool {
	if c.Type != model.ContractHTTP || c.Role != model.RoleProvider {
		return false
	}
	path, ok := c.Meta[basetypes.MetaPath].(string)
	if !ok {
		return false
	}
	return !IsHTTPPath(path)
}

// FilterHTTPPaths 过滤非 HTTP 路径契约。
// 入参 contracts 为契约列表；返回保留列表和被过滤数量。
func FilterHTTPPaths(contracts []model.Contract) (kept []model.Contract, removed int) {
	kept = make([]model.Contract, 0, len(contracts))
	for _, c := range contracts {
		if ShouldFilter(c) {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	return kept, removed
}
