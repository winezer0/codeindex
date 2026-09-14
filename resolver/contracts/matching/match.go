// Package matching — Layer 3: provider↔consumer pairing + orphan detection.
package matching

import (
	"reflect"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

type CrossLink struct {
	ContractID   string                 `json:"contract_id"`
	Provider     contractmodel.Contract `json:"provider"`
	Consumer     contractmodel.Contract `json:"consumer"`
	CrossRepo    bool                   `json:"cross_repo"`
	CrossProject bool                   `json:"cross_project"`
	IntraProject bool                   `json:"intra_project"`
}
type MatchResult struct {
	Matched         []CrossLink              `json:"matched"`
	OrphanProviders []contractmodel.Contract `json:"orphan_providers"`
	OrphanConsumers []contractmodel.Contract `json:"orphan_consumers"`
}

// Match analyzes the registry and pairs providers and consumers using tuple matching:
// (Workspace, Project, ID, Role)
func Match(reg *contractmodel.Registry) MatchResult {
	var result MatchResult
	var providers []contractmodel.Contract
	var consumers []contractmodel.Contract
	seenLinks := map[[2]string]bool{}
	for _, c := range reg.All() {
		switch c.Role {
		case contractmodel.RoleProvider:
			providers = append(providers, c)
		case contractmodel.RoleConsumer:
			consumers = append(consumers, c)
		}
	}
	for _, consumer := range consumers {
		for _, provider := range providers {
			// Workspace isolation: different workspaces do not match
			if consumer.EffectiveWorkspace() != provider.EffectiveWorkspace() {
				continue
			}
			// Same-repo project isolation; cross-repo microservices allow contract matching within the same workspace.
			if consumer.EffectiveProject() != "" && provider.EffectiveProject() != "" &&
				consumer.EffectiveProject() != provider.EffectiveProject() &&
				consumer.RepoPrefix == provider.RepoPrefix {
				continue
			}
			if !topicScopeAllowsMatch(consumer, provider) {
				continue
			}
			if !contractsMatch(consumer, provider) {
				continue
			}
			linkKey := [2]string{contractIdentity(consumer), contractIdentity(provider)}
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
	// Collect orphan contracts
	matchedProviders := map[string]bool{}
	matchedConsumers := map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[contractIdentity(link.Provider)] = true
		matchedConsumers[contractIdentity(link.Consumer)] = true
	}
	for _, p := range providers {
		if !matchedProviders[contractIdentity(p)] {
			result.OrphanProviders = append(result.OrphanProviders, p)
		}
	}
	for _, c := range consumers {
		if !matchedConsumers[contractIdentity(c)] {
			result.OrphanConsumers = append(result.OrphanConsumers, c)
		}
	}
	// RPC cross-IDL canonical join pairing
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

// contractIdentity returns a stable identity for a single contract instance to prevent identical ContractIDs from overwriting each other.
func contractIdentity(c contractmodel.Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return strings.Join([]string{c.RepoPrefix, c.EffectiveWorkspace(), c.EffectiveProject(), c.FilePath, c.SymbolID, c.ID, string(c.Role)}, "\x00")
}

// contractsMatch checks whether two contracts match.
func contractsMatch(a, b contractmodel.Contract) bool {
	// gRPC and Thrift are grouped as the same RPC type, matched by service/method name.
	if isRPCType(a.Type) && isRPCType(b.Type) {
		return rpcMatch(a, b)
	}
	// HTTP and other types are matched by type equality.
	if a.Type != b.Type {
		return false
	}
	// HTTP: matched by method + path, and by host when both sides provide one.
	if a.Type == contractmodel.ContractHTTP {
		aPath := a.Meta[basetypes.MetaPath]
		bPath := b.Meta[basetypes.MetaPath]
		aMethod := a.Meta[basetypes.MetaMethod]
		bMethod := b.Meta[basetypes.MetaMethod]
		if aPath != bPath || aMethod != bMethod {
			return false
		}
		aHost, _ := a.Meta[basetypes.MetaHTTPHost].(string)
		bHost, _ := b.Meta[basetypes.MetaHTTPHost].(string)
		return aHost == "" || bHost == "" || strings.EqualFold(aHost, bHost)
	}
	if a.Type == contractmodel.ContractTopic {
		return topicMatch(a, b)
	}
	// Other types: matched by method and type name.
	if a.Type == contractmodel.ContractGraphQL {
		return graphqlMatch(a, b)
	}
	// Matched by Meta fields.
	return metaMatch(a.Meta, b.Meta)
}

func topicScopeAllowsMatch(consumer, provider contractmodel.Contract) bool {
	if consumer.Type != contractmodel.ContractTopic || provider.Type != contractmodel.ContractTopic {
		return true
	}
	consumerTransport, _ := consumer.Meta[basetypes.MetaTransport].(string)
	providerTransport, _ := provider.Meta[basetypes.MetaTransport].(string)
	if graphrelations.NormalizeTopicTransport(consumerTransport) != "unknown" &&
		graphrelations.NormalizeTopicTransport(providerTransport) != "unknown" {
		return true
	}
	return consumer.RepoPrefix == provider.RepoPrefix &&
		consumer.EffectiveProject() != "" &&
		consumer.EffectiveProject() == provider.EffectiveProject()
}

func topicMatch(consumer, provider contractmodel.Contract) bool {
	consumerTransport, _ := consumer.Meta[basetypes.MetaTransport].(string)
	providerTransport, _ := provider.Meta[basetypes.MetaTransport].(string)
	if graphrelations.NormalizeTopicTransport(consumerTransport) != graphrelations.NormalizeTopicTransport(providerTransport) {
		return false
	}
	consumerNamespace, _ := consumer.Meta[basetypes.MetaTopicNamespace].(string)
	providerNamespace, _ := provider.Meta[basetypes.MetaTopicNamespace].(string)
	if strings.TrimSpace(consumerNamespace) != strings.TrimSpace(providerNamespace) {
		return false
	}
	consumerTopic, _ := consumer.Meta[basetypes.MetaTopic].(string)
	providerTopic, _ := provider.Meta[basetypes.MetaTopic].(string)
	return topicPatternMatches(
		graphrelations.NormalizeTopicName(consumerTopic),
		graphrelations.NormalizeTopicName(providerTopic),
	)
}

func topicPatternMatches(pattern, topic string) bool {
	if pattern == "" || topic == "" {
		return false
	}
	if pattern == topic {
		return true
	}
	patternParts := splitTopic(pattern)
	topicParts := splitTopic(topic)
	for i, patternPart := range patternParts {
		if patternPart == "#" || patternPart == ">" {
			return true
		}
		if i >= len(topicParts) {
			return false
		}
		if patternPart != "*" && patternPart != "+" && patternPart != topicParts[i] {
			return false
		}
	}
	return len(patternParts) == len(topicParts)
}

func splitTopic(topic string) []string {
	return strings.FieldsFunc(topic, func(r rune) bool { return r == '.' || r == '/' })
}
func graphqlMatch(a, b contractmodel.Contract) bool {
	aField, _ := a.Meta[basetypes.MetaField].(string)
	bField, _ := b.Meta[basetypes.MetaField].(string)
	if aField == "" || bField == "" || aField != bField {
		return false
	}
	aType, _ := a.Meta[basetypes.MetaType].(string)
	bType, _ := b.Meta[basetypes.MetaType].(string)
	return aType == "" || bType == "" || aType == bType
}

// isRPCType checks whether the type is an RPC type.
func isRPCType(t contractmodel.ContractType) bool {
	return t == contractmodel.ContractGRPC || t == contractmodel.ContractThrift
}

// rpcMatch matches RPC contracts (by service/method name).
func rpcMatch(a, b contractmodel.Contract) bool {
	aSvc, aMethod := extractRPCInfo(a)
	bSvc, bMethod := extractRPCInfo(b)
	return aSvc == bSvc && aMethod == bMethod
}

// extractRPCInfo extracts the service and method names from a contract.
func extractRPCInfo(c contractmodel.Contract) (service, method string) {
	if s, ok := c.Meta[basetypes.MetaService].(string); ok {
		service = s
	}
	if m, ok := c.Meta[basetypes.MetaMethod].(string); ok {
		method = m
	}
	if m, ok := c.Meta[basetypes.MetaOperation].(string); ok && method == "" {
		method = m
	}
	// Parse service/method from ID (unified format)
	if service == "" || method == "" {
		tn := basetypes.ToNodeFromID(c.ID)
		if tn.TypeName != "" {
			service = tn.TypeName
		}
		if tn.Method != "" {
			method = tn.Method
		}
	}
	return
}

// metaMatch matches by Meta fields.
func metaMatch(a, b map[string]any) bool {
	if a == nil || b == nil {
		return false
	}
	for k, v := range a {
		if !reflect.DeepEqual(b[k], v) {
			return false
		}
	}
	return true
}

// --- RPC canonical join ---
// rpcServiceMethod extracts the normalized service and method names from a contract.
func rpcServiceMethod(c contractmodel.Contract) (service, method string) {
	return extractRPCInfo(c)
}

// canonicalRPCSignature returns the canonical signature of an RPC contract (lowercase service/method).
func canonicalRPCSignature(c contractmodel.Contract) string {
	svc, method := rpcServiceMethod(c)
	return strings.ToLower(svc) + "/" + strings.ToLower(method)
}

// joinRPCCanonical performs cross-IDL pairing for RPC-family contracts (gRPC + Thrift) that were not
// exactly matched, using normalized service/method names.
func joinRPCCanonical(result *MatchResult) {
	// Collect matched IDs
	matchedProviders := map[string]bool{}
	matchedConsumers := map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[link.Provider.ID] = true
		matchedConsumers[link.Consumer.ID] = true
	}
	// Filter unmatched RPC providers and consumers
	var unmatchedProviders []contractmodel.Contract
	var unmatchedConsumers []contractmodel.Contract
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
	// Index providers by (workspace, canonicalSign)
	type rpcCanonicalKey struct {
		workspace string
		signature string
	}
	providerIndex := map[rpcCanonicalKey]contractmodel.Contract{}
	for _, p := range unmatchedProviders {
		k := rpcCanonicalKey{
			workspace: p.EffectiveWorkspace(),
			signature: canonicalRPCSignature(p),
		}
		// Keep the first under the same key (deterministic)
		if _, exists := providerIndex[k]; !exists {
			providerIndex[k] = p
		}
	}
	// Match consumers using canonical join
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
	// Remove matched contracts from orphan lists
	matchedProviders = map[string]bool{}
	matchedConsumers = map[string]bool{}
	for _, link := range result.Matched {
		matchedProviders[contractIdentity(link.Provider)] = true
		matchedConsumers[contractIdentity(link.Consumer)] = true
	}
	filterOrphans := func(contracts []contractmodel.Contract, matched map[string]bool) []contractmodel.Contract {
		out := make([]contractmodel.Contract, 0, len(contracts))
		for _, c := range contracts {
			if !matched[contractIdentity(c)] {
				out = append(out, c)
			}
		}
		return out
	}
	result.OrphanProviders = filterOrphans(result.OrphanProviders, matchedProviders)
	result.OrphanConsumers = filterOrphans(result.OrphanConsumers, matchedConsumers)
}

// ContractFromNode rebuilds a Contract from a KindContract node in the graph.
func ContractFromNode(n *basetypes.Node) contractmodel.Contract {
	c := contractmodel.Contract{ID: n.ID, NodeID: n.ID, QualName: n.QualName, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if v, ok := n.Meta[basetypes.MetaContractID].(string); ok && v != "" {
		c.ID = v
	}
	if v, ok := n.Meta[basetypes.MetaContractType].(string); ok {
		c.Type = contractmodel.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = contractmodel.Role(v)
	}
	if v, ok := n.Meta[basetypes.MetaSymbolID].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta[basetypes.MetaLine].(int); ok {
		c.Line = v
	} else if v, ok := n.Meta[basetypes.MetaLine].(int64); ok {
		c.Line = int(v)
	}
	if origin, ok := n.Meta[basetypes.MetaContractOrigin].(string); ok {
		c.Origin = origin
	}
	if v, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		c.Meta = v
	}
	return c
}
