package query

import (
	"reflect"
	"strings"

	"github.com/winezer0/codeindex/tools/toolscontract"
	contract "github.com/winezer0/codeindex/tools/toolscontract"
)

// Environment 返回不包含仓库数据的查询执行环境快照。
//
// 返回值：
//   - toolscontract.QueryEnvironment：稳定后端类别和可选能力集合。
func (s *Service) Environment() toolscontract.QueryEnvironment {
	if s == nil || s.store == nil {
		return contract.QueryEnvironment{Backend: "unknown"}
	}
	return contract.QueryEnvironment{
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
