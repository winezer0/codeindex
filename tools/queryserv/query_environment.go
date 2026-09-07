package queryserv

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	toolscontract "github.com/winezer0/codeindex/tools/toolscontract"
)

// Environment 返回不包含仓库数据的查询执行环境快照。
//
// 返回值：
//   - toolscontract.QueryEnvironment：稳定后端类别和可选能力集合。
func (s *Service) Environment(ctx context.Context) (toolscontract.QueryEnvironment, error) {
	if s == nil || s.store == nil {
		return toolscontract.QueryEnvironment{Backend: "unknown"}, nil
	}
	caps, err := capabilities(ctx, s.store)
	if err != nil {
		return toolscontract.QueryEnvironment{}, err
	}
	return toolscontract.QueryEnvironment{Backend: backendName(s.store), Capabilities: caps}, nil
}
func backendName(store graph_store.ContextReader) string {
	if identity, ok := store.(graph_store.BackendIdentity); ok {
		if name := identity.BackendName(); name != "" {
			return name
		}
	}
	return "generic"
}
