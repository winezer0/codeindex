package graph_memory

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// edgeIdentityError 边身份一致性错误结构体
// 用于记录 VerifyEdgeIdentities 校验时，首个出边、入边视图数据不一致的边及原因
type edgeIdentityError struct {
	edge   *basetypes.Edge // 出现异常的边实例
	reason string          // 不一致问题描述
}

// Error 实现 Go 标准 error 接口，拼接完整错误信息
// 输出格式：边身份不一致(具体原因)：源节点ID -边类型-> 目标节点ID
func (e *edgeIdentityError) Error() string {
	return "edge identity inconsistent (" + e.reason + "): " +
		e.edge.From + " -" + string(e.edge.Kind) + "-> " + e.edge.To
}
