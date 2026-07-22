// Package matching — Layer 3: provider↔consumer pairing + orphan detection.
package matching

import (
	"reflect"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

type CrossLink struct {
	ContractID   string         `json:"contract_id"`
	Provider     model.Contract `json:"provider"`
	Consumer     model.Contract `json:"consumer"`
	CrossRepo    bool           `json:"cross_repo"`
	CrossProject bool           `json:"cross_project"`
	IntraProject bool           `json:"intra_project"`
}

type MatchResult struct {
	Matched         []CrossLink      `json:"matched"`
	OrphanProviders []model.Contract `json:"orphan_providers"`
	OrphanConsumers []model.Contract `json:"orphan_consumers"`
}

// Match analyzes the registry and pairs providers and consumers using tuple matching:
// (Workspace, Project, ID, Role)
func Match(reg *model.Registry) MatchResult {
	var result MatchResult
	var providers []model.Contract
	var consumers []model.Contract
	seenLinks := map[[2]string]bool{}

	for _, c := range reg.All() {
		switch c.Role {
		case model.RoleProvider:
			providers = append(providers, c)
		case model.RoleConsumer:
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
func contractIdentity(c model.Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return strings.Join([]string{c.RepoPrefix, c.EffectiveWorkspace(), c.EffectiveProject(), c.FilePath, c.SymbolID, c.ID, string(c.Role)}, "\x00")
}

// contractsMatch checks whether two contracts match.
func contractsMatch(a, b model.Contract) bool {
	// gRPC and Thrift are grouped as the same RPC type, matched by service/method name.
	if isRPCType(a.Type) && isRPCType(b.Type) {
		return rpcMatch(a, b)
	}
	// HTTP and other types are matched by type equality.
	if a.Type != b.Type {
		return false
	}
	// HTTP: matched by method + path.
	if a.Type == model.ContractHTTP {
		aPath := a.Meta[basetypes.MetaPath]
		bPath := b.Meta[basetypes.MetaPath]
		aMethod := a.Meta[basetypes.MetaMethod]
		bMethod := b.Meta[basetypes.MetaMethod]
		return aPath == bPath && aMethod == bMethod
	}
	// Other types: matched by method and type name.
	if a.Type == model.ContractGraphQL {
		return graphqlMatch(a, b)
	}
	// Matched by Meta fields.
	return metaMatch(a.Meta, b.Meta)
}

func graphqlMatch(a, b model.Contract) bool {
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
func isRPCType(t model.ContractType) bool {
	return t == model.ContractGRPC || t == model.ContractThrift
}

// rpcMatch matches RPC contracts (by service/method name).
func rpcMatch(a, b model.Contract) bool {
	aSvc, aMethod := extractRPCInfo(a)
	bSvc, bMethod := extractRPCInfo(b)
	return aSvc == bSvc && aMethod == bMethod
}

// extractRPCInfo extracts the service and method names from a contract.
func extractRPCInfo(c model.Contract) (service, method string) {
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
func rpcServiceMethod(c model.Contract) (service, method string) {
	return extractRPCInfo(c)
}

// canonicalRPCSignature returns the canonical signature of an RPC contract (lowercase service/method).
func canonicalRPCSignature(c model.Contract) string {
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
	var unmatchedProviders []model.Contract
	var unmatchedConsumers []model.Contract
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
	providerIndex := map[rpcCanonicalKey]model.Contract{}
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
	filterOrphans := func(contracts []model.Contract, matched map[string]bool) []model.Contract {
		out := make([]model.Contract, 0, len(contracts))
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
func ContractFromNode(n *basetypes.Node) model.Contract {
	c := model.Contract{ID: n.ID, NodeID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = model.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = model.Role(v)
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
