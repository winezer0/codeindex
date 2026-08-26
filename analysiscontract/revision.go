// Package analysiscontract defines the version identity of graph analysis.
package analysiscontract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"reflect"
	"strings"

	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/stdlib"
)

const (
	// ParserContractRevision changes when parser/indexer node or edge identity
	// semantics change.
	ParserContractRevision = 4
	// ImportSemanticsRevision changes when import or re-export facts change.
	ImportSemanticsRevision = 1
	// ResolverRuleRevision changes when resolver candidate decisions change.
	ResolverRuleRevision = 2
	// ExternalAPICatalogRevision changes when the external API catalog changes.
	ExternalAPICatalogRevision = externalapi.CatalogVersion
)

var extractorRevisions = map[string]int{
	"c":          1,
	"cpp":        1,
	"csharp":     2,
	"elixir":     1,
	"go":         2,
	"java":       2,
	"javascript": 2,
	"kotlin":     1,
	"php":        1,
	"python":     2,
	"ruby":       1,
	"rust":       1,
	"typescript": 2,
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
	ExternalAPICatalogRevision    int            `json:"external_api_catalog_revision"`
	ResolverRuleFingerprint       string         `json:"resolver_rule_fingerprint"`
	StdlibCatalogFingerprint      string         `json:"stdlib_catalog_fingerprint"`
	ExternalAPICatalogFingerprint string         `json:"external_api_catalog_fingerprint"`
}

// ContractMetadata is the persisted, graph-independent part of Revision.
type ContractMetadata struct {
	ParserContractRevision        int            `json:"__codeindex_context_contract"`
	ExtractorRevisions            map[string]int `json:"extractors"`
	ImportSemanticsRevision       int            `json:"import_semantics"`
	ResolverRuleRevision          int            `json:"resolver_rules"`
	StdlibCatalogRevision         int            `json:"standard_library"`
	ExternalAPICatalogRevision    int            `json:"external_api_catalog"`
	ResolverRuleFingerprint       string         `json:"resolver_rule_fingerprint"`
	StdlibCatalogFingerprint      string         `json:"stdlib_catalog_fingerprint"`
	ExternalAPICatalogFingerprint string         `json:"external_api_catalog_fingerprint"`
}

// Current returns the analysis identity used by the current process.
func Current(projection uint64) Revision {
	resolverFingerprint := callfilter.EmbeddedFingerprint()
	stdlibFingerprint := stdlib.CatalogFingerprint()
	externalAPIFingerprint := externalapi.CatalogFingerprint()
	return Revision{
		ProjectionRevision:            projection,
		ParserContractRevision:        ParserContractRevision,
		ExtractorRevisions:            cloneExtractorRevisions(),
		ImportSemanticsRevision:       ImportSemanticsRevision,
		ResolverRuleRevision:          ResolverRuleRevision,
		StdlibCatalogRevision:         stdlib.CatalogVersion,
		ExternalAPICatalogRevision:    ExternalAPICatalogRevision,
		ResolverRuleFingerprint:       resolverFingerprint,
		StdlibCatalogFingerprint:      stdlibFingerprint,
		ExternalAPICatalogFingerprint: externalAPIFingerprint,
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
	return !reflect.DeepEqual(metadata, currentMetadata())
}

// CacheKey returns one stable identity for all cache inputs.
func (r Revision) CacheKey() string {
	data, _ := json.Marshal(r)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// Equal reports whether two revisions represent the same graph interpretation.
func (r Revision) Equal(other Revision) bool {
	return r.CacheKey() == other.CacheKey()
}

func currentMetadata() ContractMetadata {
	resolverFingerprint := callfilter.EmbeddedFingerprint()
	stdlibFingerprint := stdlib.CatalogFingerprint()
	externalAPIFingerprint := externalapi.CatalogFingerprint()
	return ContractMetadata{
		ParserContractRevision:        ParserContractRevision,
		ExtractorRevisions:            cloneExtractorRevisions(),
		ImportSemanticsRevision:       ImportSemanticsRevision,
		ResolverRuleRevision:          ResolverRuleRevision,
		StdlibCatalogRevision:         stdlib.CatalogVersion,
		ExternalAPICatalogRevision:    ExternalAPICatalogRevision,
		ResolverRuleFingerprint:       resolverFingerprint,
		StdlibCatalogFingerprint:      stdlibFingerprint,
		ExternalAPICatalogFingerprint: externalAPIFingerprint,
	}
}

func cloneExtractorRevisions() map[string]int {
	result := make(map[string]int, len(extractorRevisions))
	for language, revision := range extractorRevisions {
		result[language] = revision
	}
	return result
}
