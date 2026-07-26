package mcp

import (
	"reflect"
	"strings"
)

// QueryEnvironment 描述查询服务的后端类别和可选只读能力。
type QueryEnvironment struct {
	Backend      string
	Capabilities map[string]bool
}

// Environment 返回不包含仓库数据的查询执行环境快照。
//
// 返回值：
//   - QueryEnvironment：稳定后端类别和可选能力集合。
func (s *Service) Environment() QueryEnvironment {
	if s == nil || s.store == nil {
		return QueryEnvironment{Backend: "unknown"}
	}
	return QueryEnvironment{
		Backend:      backendName(reflect.TypeOf(s.store)),
		Capabilities: capabilities(s.store),
	}
}

func backendName(storeType reflect.Type) string {
	for storeType.Kind() == reflect.Pointer {
		storeType = storeType.Elem()
	}
	packagePath := storeType.PkgPath()
	switch {
	case strings.HasSuffix(packagePath, "/graph_sqlite"):
		return "sqlite"
	case strings.HasSuffix(packagePath, "/graph_memory"):
		return "memory"
	default:
		return "generic"
	}
}
