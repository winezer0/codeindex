package bind

import (
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// OpenAPIResolver 通过 OpenAPI operationId 匹配 provider 符号。
type OpenAPIResolver struct {
	Path string
}

// Resolve 从 contract Meta 中的 path + method 出发匹配候选符号。
func (r *OpenAPIResolver) Resolve(c model.Contract, candidates []NodeInfo) (string, float64, bool) {
	operationID, _ := c.Meta[basetypes.MetaOperationID].(string)
	path, _ := c.Meta[basetypes.MetaPath].(string)
	method, _ := c.Meta[basetypes.MetaMethod].(string)

	var bestID string
	var bestConf float64

	for _, cand := range candidates {
		name := cand.Name

		// 高 confidence: 函数名包含 operationId
		if operationID != "" && strings.Contains(name, operationID) {
			return cand.ID, 0.95, true
		}

		// 中 confidence: 路径+方法匹配的路由声明
		if path != "" && method != "" {
			if strings.Contains(name, method) && strings.Contains(name, path) {
				bestID = cand.ID
				bestConf = 0.8
			}
		}

		// 低 confidence: 仅方法名匹配
		if method != "" && strings.Contains(name, method) {
			if bestConf < 0.6 {
				bestID = cand.ID
				bestConf = 0.6
			}
		}
	}

	if bestID != "" {
		return bestID, bestConf, true
	}
	return "", 0, false
}
