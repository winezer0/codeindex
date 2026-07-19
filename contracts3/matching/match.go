// Package matching — Layer 3: provider↔consumer 配对 + 孤儿检测。
package matching

import (
	"sort"
	"strings"

	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/parser/basetypes"
)

type CrossLink struct {
	ContractID   string              `json:"contract_id"`
	Provider     contracts3.Contract `json:"provider"`
	Consumer     contracts3.Contract `json:"consumer"`
	CrossRepo    bool                `json:"cross_repo"`
	CrossProject bool                `json:"cross_project"`
	IntraProject bool                `json:"intra_project"`
}

type MatchResult struct {
	Matched         []CrossLink           `json:"matched"`
	OrphanProviders []contracts3.Contract `json:"orphan_providers"`
	OrphanConsumers []contracts3.Contract `json:"orphan_consumers"`
}

// Match 分析注册表并配对 provider 和 consumer，使用四元组匹配：
// (Workspace, Project, ID, Role)
func Match(reg *contracts3.Registry) MatchResult {
	var result MatchResult
	providersByID := map[string]contracts3.Contract{}
	consumersByID := map[string]contracts3.Contract{}
	seenLinks := map[[2]string]bool{}

	for _, c := range reg.All() {
		switch c.Role {
		case contracts3.RoleProvider:
			providersByID[c.ID] = c
		case contracts3.RoleConsumer:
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

	// Sort results for deterministic output (map iteration order is random in goroutine).
	sort.Slice(result.Matched, func(i, j int) bool {
		if result.Matched[i].ContractID != result.Matched[j].ContractID {
			return result.Matched[i].ContractID < result.Matched[j].ContractID
		}
		return result.Matched[i].Consumer.ID < result.Matched[j].Consumer.ID
	})
	sort.Slice(result.OrphanProviders, func(i, j int) bool {
		return result.OrphanProviders[i].ID < result.OrphanProviders[j].ID
	})
	sort.Slice(result.OrphanConsumers, func(i, j int) bool {
		return result.OrphanConsumers[i].ID < result.OrphanConsumers[j].ID
	})

	return result
}

// contractsMatch 判断两个契约是否匹配。
func contractsMatch(a, b contracts3.Contract) bool {
	// gRPC 和 Thrift 归为同一类 RPC，通过 service/method 名称匹配
	if isRPCType(a.Type) && isRPCType(b.Type) {
		return rpcMatch(a, b)
	}
	// HTTP 和其他类型通过类型相等匹配
	if a.Type != b.Type {
		return false
	}
	// HTTP: 通过 method + path 匹配
	if a.Type == contracts3.ContractHTTP {
		aPath := a.Meta[basetypes.MetaPath]
		bPath := b.Meta[basetypes.MetaPath]
		aMethod := a.Meta[basetypes.MetaMethod]
		bMethod := b.Meta[basetypes.MetaMethod]
		return aPath == bPath && aMethod == bMethod
	}
	// 其他类型：通过 method 和 type name 匹配
	return metaMatch(a.Meta, b.Meta)
}

// isRPCType 判断是否为 RPC 类型。
func isRPCType(t contracts3.ContractType) bool {
	return t == contracts3.ContractGRPC || t == contracts3.ContractThrift
}

// rpcMatch 匹配 RPC 契约（通过 service/method 名称）。
func rpcMatch(a, b contracts3.Contract) bool {
	aSvc, aMethod := extractRPCInfo(a)
	bSvc, bMethod := extractRPCInfo(b)
	return aSvc == bSvc && aMethod == bMethod
}

// extractRPCInfo 从契约中提取 service 和 method 名称。
func extractRPCInfo(c contracts3.Contract) (service, method string) {
	if s, ok := c.Meta[basetypes.MetaService].(string); ok {
		service = s
	}
	if m, ok := c.Meta[basetypes.MetaMethod].(string); ok {
		method = m
	}
	if m, ok := c.Meta[basetypes.MetaOperation].(string); ok && method == "" {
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

// rpcServiceMethod 从契约中提取规范化的 service 和 method 名称。
func rpcServiceMethod(c contracts3.Contract) (service, method string) {
	return extractRPCInfo(c)
}

// canonicalRPCSignature 返回 RPC 契约的规范签名（小写 service/method）。
func canonicalRPCSignature(c contracts3.Contract) string {
	svc, method := rpcServiceMethod(c)
	return strings.ToLower(svc) + "/" + strings.ToLower(method)
}

// joinRPCCanonical 对未精确匹配的 RPC-family 契约（gRPC + Thrift），
// 通过规范化 service/method 名称进行跨IDL配对。
func joinRPCCanonical(result *MatchResult) {
	// 收集已匹配 ID
	matchedProviders := map[string]bool{}
	matchedConsumers := map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[link.Provider.ID] = true
		matchedConsumers[link.Consumer.ID] = true
	}

	// 筛选未匹配的 RPC 提供方与消费方
	var unmatchedProviders []contracts3.Contract
	var unmatchedConsumers []contracts3.Contract
	for _, p := range result.OrphanProviders {
		if isRPCType(p.Type) {
			unmatchedProviders = append(unmatchedProviders, p)
		}
	}
	for _, c := range result.OrphanConsumers {
		if isRPCType(c.Type) {
			unmatchedConsumers = append(unmatchedConsumers, c)
		}
	}

	// 按 (workspace, canonicalSign) 索引提供方
	type rpcCanonicalKey struct {
		workspace string
		signature string
	}
	providerIndex := map[rpcCanonicalKey]contracts3.Contract{}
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
	filterOrphans := func(contracts []contracts3.Contract, matched map[string]bool) []contracts3.Contract {
		out := make([]contracts3.Contract, 0, len(contracts))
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

// ContractFromNode 从 graph 的 KindContract 节点重建 Contract。
func ContractFromNode(n *basetypes.Node) contracts3.Contract {
	c := contracts3.Contract{ID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = contracts3.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = contracts3.Role(v)
	}
	if v, ok := n.Meta[basetypes.MetaSymbolID].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta[basetypes.MetaLine].(int); ok {
		c.Line = v
	} else if v, ok := n.Meta[basetypes.MetaLine].(int64); ok {
		c.Line = int(v)
	}
	if v, ok := n.Meta[basetypes.MetaConfidence].(float64); ok {
		c.Confidence = v
	}
	if v, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		c.Meta = v
	}
	return c
}
