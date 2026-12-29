// Package analysiscontract defines the version identity of graph analysis.
package analysiscontract

import (
	"encoding/json"
	"io"
	"reflect"
	"strings"

	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
	"github.com/winezer0/parser/langmeta/thirdparty"

	"github.com/winezer0/parser/contenthash"
)

const (
	// ParserContractRevision changes when parser/indexer node or edge identity,
	// persisted source-coordinate or diagnostic semantics, or shared source-admission policy change.
	ParserContractRevision = 142
	// ImportSemanticsRevision changes when import or re-export facts change.
	ImportSemanticsRevision = 13
	// ResolverRuleRevision changes when resolver candidate decisions change.
	ResolverRuleRevision = 143
	// ExternalAPICatalogRevision changes when the external API catalog changes.
	ExternalAPICatalogRevision = externalapi.CatalogVersion
	// ThirdPartyPackageRevision changes when common-package classification rules change.
	ThirdPartyPackageRevision   = thirdparty.PackageRulesVersion
	FullValueFlowStatusDisabled = "disabled"
	FullValueFlowStatusComplete = "complete"
	FullValueFlowStatusPartial  = "partial"
)

var extractorRevisions = map[string]int{
	"c":          31,
	"cpp":        56,
	"csharp":     68,
	"elixir":     1,
	"go":         114,
	"java":       65,
	"javascript": 47,
	"kotlin":     43,
	"mybatis":    1,
	"php":        73,
	"python":     76,
	"ruby":       1,
	"rust":       75,
	"typescript": 130,
}

// Revision is the complete identity used by query and projection caches.
// ProjectionRevision is graph-instance state; the remaining fields identify
// the analysis contract that produced or interprets the graph.
type Revision struct {
	ProjectionRevision            uint64         `json:"projection_revision"`
	ParserContractRevision        int            `json:"parser_contract_revision"`
	ExtractorRevisions            map[string]int `json:"extractors"`
	ImportSemanticsRevision       int            `json:"import_semantics_revision"`
	ResolverRuleRevision          int            `json:"resolver_rule_revision"`
	StdlibCatalogRevision         int            `json:"stdlib_catalog_revision"`
	BuiltinCatalogRevision        int            `json:"builtin_catalog_revision"`
	ExternalAPICatalogRevision    int            `json:"external_api_catalog_revision"`
	ThirdPartyPackageRevision     int            `json:"thirdparty_package_revision"`
	ResolverRuleFingerprint       string         `json:"resolver_rule_fingerprint"`
	StdlibCatalogFingerprint      string         `json:"stdlib_catalog_fingerprint"`
	BuiltinCatalogFingerprint     string         `json:"builtin_catalog_fingerprint"`
	ExternalAPICatalogFingerprint string         `json:"external_api_catalog_fingerprint"`
	ThirdPartyPackageFingerprint  string         `json:"thirdparty_package_fingerprint"`
}

// ContractMetadata is the persisted, graph-independent part of Revision.
type ContractMetadata struct {
	SystemEnvironments            map[string]basetypes.SystemEnvironment `json:"system_environments,omitempty"`
	ParserContractRevision        int                                    `json:"__codeindex_context_contract"`
	ExtractorRevisions            map[string]int                         `json:"extractors"`
	ImportSemanticsRevision       int                                    `json:"import_semantics"`
	ResolverRuleRevision          int                                    `json:"resolver_rules"`
	StdlibCatalogRevision         int                                    `json:"standard_library"`
	BuiltinCatalogRevision        int                                    `json:"builtin_catalog"`
	ExternalAPICatalogRevision    int                                    `json:"external_api_catalog"`
	ThirdPartyPackageRevision     int                                    `json:"thirdparty_package"`
	ResolverRuleFingerprint       string                                 `json:"resolver_rule_fingerprint"`
	StdlibCatalogFingerprint      string                                 `json:"stdlib_catalog_fingerprint"`
	BuiltinCatalogFingerprint     string                                 `json:"builtin_catalog_fingerprint"`
	ExternalAPICatalogFingerprint string                                 `json:"external_api_catalog_fingerprint"`
	ThirdPartyPackageFingerprint  string                                 `json:"thirdparty_package_fingerprint"`
	StdlibCallableFallbackEnabled *bool                                  `json:"stdlib_callable_fallback_enabled,omitempty"`
	BaseValueFlowEnabled          *bool                                  `json:"base_value_flow_enabled,omitempty"`
	FullValueFlowEnabled          *bool                                  `json:"full_value_flow_enabled,omitempty"`
	FullValueFlowStatus           string                                 `json:"full_value_flow_status,omitempty"`
}

// DataflowCapabilities is the validated build-time flow capability persisted with an index.
type DataflowCapabilities struct {
	BaseValueFlowEnabled bool
	FullValueFlowEnabled bool
	FullValueFlowStatus  string
}

// Current returns the analysis identity used by the current process.
func Current(projection uint64) Revision {
	resolverFingerprint := callfilter.EmbeddedFingerprint()
	stdlibFingerprint := stdlib.CatalogFingerprint()
	builtinFingerprint := builtin.CatalogFingerprint()
	externalAPIFingerprint := externalapi.CatalogFingerprint()
	thirdPartyPackageFingerprint := thirdparty.PackageRulesFingerprint()
	return Revision{
		ProjectionRevision:            projection,
		ParserContractRevision:        ParserContractRevision,
		ExtractorRevisions:            cloneExtractorRevisions(),
		ImportSemanticsRevision:       ImportSemanticsRevision,
		ResolverRuleRevision:          ResolverRuleRevision,
		StdlibCatalogRevision:         stdlib.CatalogVersion,
		BuiltinCatalogRevision:        builtin.CatalogVersion,
		ExternalAPICatalogRevision:    ExternalAPICatalogRevision,
		ThirdPartyPackageRevision:     ThirdPartyPackageRevision,
		ResolverRuleFingerprint:       resolverFingerprint,
		StdlibCatalogFingerprint:      stdlibFingerprint,
		BuiltinCatalogFingerprint:     builtinFingerprint,
		ExternalAPICatalogFingerprint: externalAPIFingerprint,
		ThirdPartyPackageFingerprint:  thirdPartyPackageFingerprint,
	}
}

// ContractSnapshot returns the persisted contract identity without graph
// mutation state.
func ContractSnapshot() string {
	data, err := json.Marshal(currentMetadata())
	if err != nil {
		return "{}"
	}
	return string(data)
}

// ContractSnapshotWithStdlibCallableFallback returns the persisted contract plus runtime indexing policy.
func ContractSnapshotWithStdlibCallableFallback(enabled bool) string {
	return ContractSnapshotWithIndexCapabilities(enabled, false)
}

// ContractSnapshotWithIndexCapabilities records build-time capabilities whose
// changes require a replacement index.
func ContractSnapshotWithIndexCapabilities(stdlibFallbackEnabled, fullValueFlowEnabled bool) string {
	return ContractSnapshotWithDataflowCapabilities(stdlibFallbackEnabled, true, fullValueFlowEnabled)
}

// ContractSnapshotWithDataflowCapabilities records base and full value-flow build capabilities.
func ContractSnapshotWithDataflowCapabilities(stdlibFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled bool) string {
	status := FullValueFlowStatusDisabled
	if fullValueFlowEnabled {
		status = FullValueFlowStatusComplete
	}
	return ContractSnapshotWithDataflowCapabilitiesAndStatus(stdlibFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled, status)
}

// ContractSnapshotWithIndexCapabilitiesAndStatus records requested capabilities and the build's completion state.
func ContractSnapshotWithIndexCapabilitiesAndStatus(stdlibFallbackEnabled, fullValueFlowEnabled bool, fullValueFlowStatus string) string {
	return ContractSnapshotWithDataflowCapabilitiesAndStatus(stdlibFallbackEnabled, true, fullValueFlowEnabled, fullValueFlowStatus)
}

// ContractSnapshotWithDataflowCapabilitiesAndStatus records requested flow capabilities and build completion.
func ContractSnapshotWithDataflowCapabilitiesAndStatus(stdlibFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled bool, fullValueFlowStatus string) string {
	metadata := currentMetadata()
	metadata.StdlibCallableFallbackEnabled = &stdlibFallbackEnabled
	metadata.BaseValueFlowEnabled = &baseValueFlowEnabled
	metadata.FullValueFlowEnabled = &fullValueFlowEnabled
	metadata.FullValueFlowStatus = fullValueFlowStatus
	data, err := json.Marshal(metadata)
	if err != nil {
		return "{}"
	}
	return string(data)
}

// ContractStale reports whether persisted metadata requires a full rebuild.
func ContractStale(stored string) bool {
	var metadata ContractMetadata
	if stored == "" {
		return true
	}
	decoder := json.NewDecoder(strings.NewReader(stored))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&metadata); err != nil {
		return true
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return true
	}
	if !validSystemEnvironments(metadata.SystemEnvironments) {
		return true
	}
	metadata.SystemEnvironments = nil
	metadata.StdlibCallableFallbackEnabled = nil
	metadata.BaseValueFlowEnabled = nil
	metadata.FullValueFlowEnabled = nil
	metadata.FullValueFlowStatus = ""
	return !reflect.DeepEqual(metadata, currentMetadata())
}

// RuntimeContractStale reports whether base contract or callable fallback policy changed.
func RuntimeContractStale(stored string, stdlibCallableFallbackEnabled bool) bool {
	return RuntimeIndexContractStale(stored, stdlibCallableFallbackEnabled, false)
}

// RuntimeIndexContractStale reports whether the persisted build capabilities
// match the capabilities requested for the next index.
func RuntimeIndexContractStale(stored string, stdlibCallableFallbackEnabled, fullValueFlowEnabled bool) bool {
	return RuntimeDataflowContractStale(stored, stdlibCallableFallbackEnabled, true, fullValueFlowEnabled)
}

// RuntimeDataflowContractStale reports whether persisted base/full flow capabilities match the next build.
func RuntimeDataflowContractStale(stored string, stdlibCallableFallbackEnabled, baseValueFlowEnabled, fullValueFlowEnabled bool) bool {
	if ContractStale(stored) {
		return true
	}
	var metadata ContractMetadata
	if json.Unmarshal([]byte(stored), &metadata) != nil || metadata.StdlibCallableFallbackEnabled == nil {
		return true
	}
	if *metadata.StdlibCallableFallbackEnabled != stdlibCallableFallbackEnabled || metadata.BaseValueFlowEnabled == nil ||
		*metadata.BaseValueFlowEnabled != baseValueFlowEnabled || metadata.FullValueFlowEnabled == nil {
		return true
	}
	if *metadata.FullValueFlowEnabled != fullValueFlowEnabled {
		return true
	}
	if !fullValueFlowEnabled {
		return metadata.FullValueFlowStatus != FullValueFlowStatusDisabled
	}
	return metadata.FullValueFlowStatus != FullValueFlowStatusComplete && metadata.FullValueFlowStatus != FullValueFlowStatusPartial
}

// CacheKey returns one stable identity for all cache inputs.
func (r Revision) CacheKey() string {
	data, _ := json.Marshal(r)
	return contenthash.FullHex(data)
}

// Equal reports whether two revisions represent the same graph interpretation.
func (r Revision) Equal(other Revision) bool {
	return r.CacheKey() == other.CacheKey()
}
func currentMetadata() ContractMetadata {
	resolverFingerprint := callfilter.EmbeddedFingerprint()
	stdlibFingerprint := stdlib.CatalogFingerprint()
	builtinFingerprint := builtin.CatalogFingerprint()
	externalAPIFingerprint := externalapi.CatalogFingerprint()
	thirdPartyPackageFingerprint := thirdparty.PackageRulesFingerprint()
	return ContractMetadata{
		ParserContractRevision:        ParserContractRevision,
		ExtractorRevisions:            cloneExtractorRevisions(),
		ImportSemanticsRevision:       ImportSemanticsRevision,
		ResolverRuleRevision:          ResolverRuleRevision,
		StdlibCatalogRevision:         stdlib.CatalogVersion,
		BuiltinCatalogRevision:        builtin.CatalogVersion,
		ExternalAPICatalogRevision:    ExternalAPICatalogRevision,
		ThirdPartyPackageRevision:     ThirdPartyPackageRevision,
		ResolverRuleFingerprint:       resolverFingerprint,
		StdlibCatalogFingerprint:      stdlibFingerprint,
		BuiltinCatalogFingerprint:     builtinFingerprint,
		ExternalAPICatalogFingerprint: externalAPIFingerprint,
		ThirdPartyPackageFingerprint:  thirdPartyPackageFingerprint,
	}
}
func cloneExtractorRevisions() map[string]int {
	result := make(map[string]int, len(extractorRevisions))
	for language, revision := range extractorRevisions {
		result[language] = revision
	}
	return result
}
