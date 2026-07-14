// Package contracts2 — Layer 3: Matching（匹配层）
// 提供契约匹配功能：provider↔consumer 配对 + 孤儿检测。
package contracts2

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// Match 分析注册表并配对 provider 和 consumer，使用四元组匹配：
// (Workspace, Project, ID, Role)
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
			// 工作空间隔离：不同 workspace 不匹配
			if consumer.EffectiveWorkspace() != provider.EffectiveWorkspace() {
				continue
			}
			// 项目隔离：不同 project 不匹配（除非一方无 project 标识）
			if consumer.EffectiveProject() != "" && provider.EffectiveProject() != "" &&
				consumer.EffectiveProject() != provider.EffectiveProject() {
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
				ContractID:   provider.ID,
				Provider:     provider,
				Consumer:     consumer,
				CrossRepo:    consumer.RepoPrefix != provider.RepoPrefix,
				CrossProject: consumer.EffectiveProject() != provider.EffectiveProject(),
				IntraProject: consumer.EffectiveProject() == provider.EffectiveProject() &&
					consumer.EffectiveProject() != "",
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

	// RPC 跨 IDL 规范加入配对
	joinRPCCanonical(&result)

	return result
}

// CrossLink 表示一对匹配的 provider-consumer。
type CrossLink struct {
	ContractID   string
	Provider     Contract
	Consumer     Contract
	CrossRepo    bool
	CrossProject bool // 跨项目匹配（同 workspace 不同 project）
	IntraProject bool // 项目内匹配（同 project）
}

// MatchResult 是一次匹配的结果。
type MatchResult struct {
	Matched         []CrossLink
	OrphanProviders []Contract
	OrphanConsumers []Contract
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

// --- RPC canonical join ---

// isRPCFamily 判断契约是否属于 RPC 家族（gRPC 或 Thrift）。
func isRPCFamily(c Contract) bool {
	return isRPCType(c.Type)
}

// rpcServiceMethod 从契约中提取规范化的 service 和 method 名称。
// 优先从 Meta["service"] + Meta["method"] 获取，其次从契约 ID 解析。
func rpcServiceMethod(c Contract) (service, method string) {
	return extractRPCInfo(c)
}

// rpcGroupID 返回方法级的契约分组标识。
// 若能从 Meta 或 ID 中解析出 service/method 则返回 "service/method"，
// 否则返回契约原始 ID。
func rpcGroupID(c Contract) string {
	svc, method := rpcServiceMethod(c)
	if svc != "" && method != "" {
		return svc + "/" + method
	}
	return c.ID
}

// canonicalRPCSignature 返回 RPC 契约的规范签名（小写 service/method）。
// 用于跨 IDL 匹配时消除命名风格差异。
func canonicalRPCSignature(c Contract) string {
	svc, method := rpcServiceMethod(c)
	return strings.ToLower(svc) + "/" + strings.ToLower(method)
}

// joinRPCCanonical 对未精确匹配的 RPC-family 契约（gRPC + Thrift），
// 通过规范化 service/method 名称进行跨IDL配对。
// IDL 定义和生成的stub调用点常有字面差异（包限定名 vs 裸服务名、
// PascalCase vs camelCase），此函数恢复这些配对。
func joinRPCCanonical(result *MatchResult) {
	// 收集已匹配 ID
	matchedProviders := map[string]bool{}
	matchedConsumers := map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[link.Provider.ID] = true
		matchedConsumers[link.Consumer.ID] = true
	}

	// 筛选未匹配的 RPC 提供方与消费方
	var unmatchedProviders []Contract
	var unmatchedConsumers []Contract
	for _, p := range result.OrphanProviders {
		if isRPCFamily(p) {
			unmatchedProviders = append(unmatchedProviders, p)
		}
	}
	for _, c := range result.OrphanConsumers {
		if isRPCFamily(c) {
			unmatchedConsumers = append(unmatchedConsumers, c)
		}
	}

	// 按 (workspace, canonicalSign) 索引提供方
	type rpcCanonicalKey struct {
		workspace string
		signature string
	}
	providerIndex := map[rpcCanonicalKey]Contract{}
	for _, p := range unmatchedProviders {
		k := rpcCanonicalKey{
			workspace: p.EffectiveWorkspace(),
			signature: canonicalRPCSignature(p),
		}
		// 同 key 下保留第一个（确定性）
		if _, exists := providerIndex[k]; !exists {
			providerIndex[k] = p
		}
	}

	// 用 canonical join 匹配消费方
	seenCanonical := map[[2]string]bool{}
	for _, consumer := range unmatchedConsumers {
		k := rpcCanonicalKey{
			workspace: consumer.EffectiveWorkspace(),
			signature: canonicalRPCSignature(consumer),
		}
		provider, ok := providerIndex[k]
		if !ok {
			continue
		}
		linkKey := [2]string{consumer.ID, provider.ID}
		if seenCanonical[linkKey] {
			continue
		}
		seenCanonical[linkKey] = true
		result.Matched = append(result.Matched, CrossLink{
			ContractID:   provider.ID,
			Provider:     provider,
			Consumer:     consumer,
			CrossRepo:    consumer.RepoPrefix != provider.RepoPrefix,
			CrossProject: consumer.EffectiveProject() != provider.EffectiveProject(),
			IntraProject: consumer.EffectiveProject() == provider.EffectiveProject() &&
				consumer.EffectiveProject() != "",
		})
	}

	// 从孤儿列表中移除已匹配的契约
	matchedProviders = map[string]bool{}
	matchedConsumers = map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[link.Provider.ID] = true
		matchedConsumers[link.Consumer.ID] = true
	}
	filterOrphans := func(contracts []Contract, matched map[string]bool) []Contract {
		out := make([]Contract, 0, len(contracts))
		for _, c := range contracts {
			if !matched[c.ID] {
				out = append(out, c)
			}
		}
		return out
	}
	result.OrphanProviders = filterOrphans(result.OrphanProviders, matchedProviders)
	result.OrphanConsumers = filterOrphans(result.OrphanConsumers, matchedConsumers)
}

// Ensure strings is used
var _ = strings.TrimPrefix

// Ensure basetypes is used
var _ = basetypes.KindContract
