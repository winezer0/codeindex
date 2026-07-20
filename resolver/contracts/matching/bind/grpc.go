package bind

import (
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// GRPCResolver 通过 gRPC 服务注册模式匹配 provider 符号。
type GRPCResolver struct {
	ProtoFiles []string
}

// Resolve 从 contract Meta[basetypes.MetaService] + Meta[basetypes.MetaMethod] 出发匹配候选符号。
func (r *GRPCResolver) Resolve(c model.Contract, candidates []NodeInfo) (string, float64, bool) {
	serviceName, _ := c.Meta[basetypes.MetaService].(string)
	if serviceName == "" {
		return "", 0, false
	}

	var bestID string
	var bestConf float64

	for _, cand := range candidates {
		name := cand.Name

		// 高 confidence: Register<Service>Server 调用
		if strings.Contains(name, "Register"+serviceName+"Server") {
			return cand.ID, 0.95, true
		}

		// 中 confidence: <Service>Server 接口实现
		if strings.Contains(name, serviceName+"Server") {
			if cand.Kind == "interface" || cand.Kind == "struct" {
				bestID = cand.ID
				bestConf = 0.8
			}
		}

		// 低 confidence: proto 文件中的服务声明
		if strings.HasSuffix(cand.FilePath, ".proto") && strings.Contains(name, serviceName) {
			if bestConf < 0.7 {
				bestID = cand.ID
				bestConf = 0.7
			}
		}
	}

	if bestID != "" {
		return bestID, bestConf, true
	}
	return "", 0, false
}
