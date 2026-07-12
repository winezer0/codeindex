// Package contracts2 提供契约匹配功能。
package contracts2

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Match 分析注册表并配对 provider 和 consumer。
func Match(reg *Registry) MatchResult {
	var result MatchResult
	providersByID := map[string]Contract{}
	consumersByID := map[string]Contract{}
	seenLinks := map[[2]string]bool{}

	for _, c := range reg.All() {
		switch c.Role {
		case RoleProvider:
			providersByID[c.ID] = c
		case RoleConsumer:
			consumersByID[c.ID] = c
		}
	}

	for _, consumer := range consumersByID {
		for _, provider := range providersByID {
			if consumer.EffectiveWorkspace() != provider.EffectiveWorkspace() {
				continue
			}
			if !contractsMatch(consumer, provider) {
				continue
			}
			linkKey := [2]string{consumer.ID, provider.ID}
			if seenLinks[linkKey] {
				continue
			}
			seenLinks[linkKey] = true
			result.Matched = append(result.Matched, CrossLink{
				ContractID: provider.ID,
				Provider:   provider,
				Consumer:   consumer,
				CrossRepo:  consumer.RepoPrefix != provider.RepoPrefix,
			})
		}
	}

	// 收集孤立契约
	matchedProviders := map[string]bool{}
	matchedConsumers := map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[link.Provider.ID] = true
		matchedConsumers[link.Consumer.ID] = true
	}
	for _, p := range providersByID {
		if !matchedProviders[p.ID] {
			result.OrphanProviders = append(result.OrphanProviders, p)
		}
	}
	for _, c := range consumersByID {
		if !matchedConsumers[c.ID] {
			result.OrphanConsumers = append(result.OrphanConsumers, c)
		}
	}

	return result
}

// CrossLink 表示一对匹配的 provider-consumer。
type CrossLink struct {
	ContractID string
	Provider   Contract
	Consumer   Contract
	CrossRepo  bool
}

// MatchResult 是一次匹配的结果。
type MatchResult struct {
	Matched          []CrossLink
	OrphanProviders  []Contract
	OrphanConsumers  []Contract
}

// contractsMatch 判断两个契约是否匹配。
func contractsMatch(a, b Contract) bool {
	// gRPC 和 Thrift 归为同一类 RPC，通过 service/method 名称匹配
	if isRPCType(a.Type) && isRPCType(b.Type) {
		return rpcMatch(a, b)
	}
	// HTTP 和其他类型通过类型相等匹配
	if a.Type != b.Type {
		return false
	}
	// HTTP: 通过 method + path 匹配
	if a.Type == ContractHTTP {
		aPath := a.Meta["path"]
		bPath := b.Meta["path"]
		return aPath == bPath
	}
	// 其他类型：通过 method 和 type name 匹配
	return metaMatch(a.Meta, b.Meta)
}

// isRPCType 判断是否为 RPC 类型。
func isRPCType(t ContractType) bool {
	return t == ContractGRPC || t == ContractThrift
}

// rpcMatch 匹配 RPC 契约（通过 service/method 名称）。
func rpcMatch(a, b Contract) bool {
	// 提取 service 和 method
	aSvc, aMethod := extractRPCInfo(a)
	bSvc, bMethod := extractRPCInfo(b)
	return aSvc == bSvc && aMethod == bMethod
}

// extractRPCInfo 从契约中提取 service 和 method 名称。
func extractRPCInfo(c Contract) (service, method string) {
	if s, ok := c.Meta["service"].(string); ok {
		service = s
	}
	if m, ok := c.Meta["method"].(string); ok {
		method = m
	}
	if m, ok := c.Meta["operation"].(string); ok && method == "" {
		method = m
	}
	// 从 ID 解析 service/method（统一格式）
	if service == "" || method == "" {
		tn := basetypes.ParseUnifiedNodeID(c.ID)
		if tn.TypeName != "" {
			service = tn.TypeName
		}
		if tn.Method != "" {
			method = tn.Method
		}
	}
	return
}

// metaMatch 通过 Meta 字段匹配。
func metaMatch(a, b map[string]any) bool {
	if a == nil || b == nil {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Ensure strings is used
var _ = strings.TrimPrefix

// Ensure basetypes is used
var _ = basetypes.KindContract
