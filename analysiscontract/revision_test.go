package analysiscontract

import (
	"encoding/json"
	"testing"

	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/externalapi"
	"github.com/winezer0/parser/langmeta/thirdparty"
)

func TestCurrentIncludesAllAnalysisInputs(t *testing.T) {
	revision := Current(17)
	if revision.ProjectionRevision != 17 || revision.ParserContractRevision != ParserContractRevision {
		t.Fatalf("revision = %#v", revision)
	}
	if revision.StdlibCatalogRevision == 0 || revision.BuiltinCatalogRevision == 0 || revision.ExternalAPICatalogRevision == 0 || revision.ThirdPartyPackageRevision == 0 ||
		revision.ResolverRuleFingerprint == "" || revision.StdlibCatalogFingerprint == "" || revision.BuiltinCatalogFingerprint == "" ||
		revision.ExternalAPICatalogFingerprint == "" || revision.ThirdPartyPackageFingerprint == "" {
		t.Fatalf("catalog revisions = %#v", revision)
	}
	if revision.ExternalAPICatalogFingerprint == revision.StdlibCatalogFingerprint {
		t.Fatal("external API catalog fingerprint must use its own identity namespace")
	}
	if revision.ExternalAPICatalogFingerprint != externalapi.CatalogFingerprint() {
		t.Fatal("analysis contract must use the independent external API catalog fingerprint")
	}
	if revision.BuiltinCatalogFingerprint != builtin.CatalogFingerprint() {
		t.Fatal("analysis contract must include the built-in catalog fingerprint")
	}
	if revision.ThirdPartyPackageFingerprint != thirdparty.PackageRulesFingerprint() {
		t.Fatal("analysis contract must include the independent third-party package fingerprint")
	}
	for _, language := range []string{"go", "javascript", "typescript"} {
		if revision.ExtractorRevisions[language] == 0 {
			t.Fatalf("missing extractor revision for %s", language)
		}
	}
}

// TestChangedExtractorRevisionInvalidatesStoredGraph verifies stale graph rejection.
func TestChangedExtractorRevisionInvalidatesStoredGraph(t *testing.T) {
	for _, language := range []string{"c", "cpp", "csharp", "go", "java", "javascript", "kotlin", "php", "python", "rust", "typescript"} {
		t.Run(language, func(t *testing.T) {
			metadata := currentMetadata()
			metadata.ExtractorRevisions[language]--
			stored, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			if !ContractStale(string(stored)) {
				t.Fatalf("old %s extractor output was accepted", language)
			}
		})
	}
}
func TestCacheKeyChangesWithAnyRevisionInput(t *testing.T) {
	base := Current(1)
	cases := []Revision{
		func() Revision { value := base; value.ProjectionRevision++; return value }(),
		func() Revision { value := base; value.ParserContractRevision++; return value }(),
		func() Revision { value := base; value.ImportSemanticsRevision++; return value }(),
		func() Revision { value := base; value.ResolverRuleRevision++; return value }(),
		func() Revision { value := base; value.StdlibCatalogRevision++; return value }(),
		func() Revision { value := base; value.BuiltinCatalogRevision++; return value }(),
		func() Revision { value := base; value.ExternalAPICatalogRevision++; return value }(),
		func() Revision { value := base; value.ThirdPartyPackageRevision++; return value }(),
		func() Revision { value := base; value.ResolverRuleFingerprint += "x"; return value }(),
		func() Revision { value := base; value.StdlibCatalogFingerprint += "x"; return value }(),
		func() Revision { value := base; value.BuiltinCatalogFingerprint += "x"; return value }(),
		func() Revision { value := base; value.ExternalAPICatalogFingerprint += "x"; return value }(),
		func() Revision { value := base; value.ThirdPartyPackageFingerprint += "x"; return value }(),
	}
	for i, candidate := range cases {
		if base.Equal(candidate) {
			t.Fatalf("case %d did not change cache identity", i)
		}
	}
}
func TestContractSnapshotRoundTrip(t *testing.T) {
	snapshot := ContractSnapshot()
	if ContractStale(snapshot) {
		t.Fatalf("current contract is stale: %s", snapshot)
	}
	var metadata ContractMetadata
	if err := json.Unmarshal([]byte(snapshot), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.ParserContractRevision != ParserContractRevision {
		t.Fatalf("contract = %#v", metadata)
	}
}
func TestContractStaleRejectsUnknownFields(t *testing.T) {
	snapshot := ContractSnapshot()
	if ContractStale(snapshot[:len(snapshot)-1]+`,"future":1}`) == false {
		t.Fatal("contract with an unknown field was accepted")
	}
}

// TestRuntimePolicyIdentity rejects missing and mismatched callable fallback policies.
func TestRuntimePolicyIdentity(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			stored := ContractSnapshotWithStdlibCallableFallback(enabled)
			if ContractStale(stored) || RuntimeContractStale(stored, enabled) {
				t.Fatal("current runtime policy requires an unexpected rebuild")
			}
			if !RuntimeContractStale(stored, !enabled) {
				t.Fatal("changed runtime policy did not invalidate the graph")
			}
		})
	}
	if !RuntimeContractStale(ContractSnapshot(), false) {
		t.Fatal("missing runtime policy did not invalidate the graph")
	}
}

func TestRuntimeIndexContractDetectsFullValueFlowConfiguration(t *testing.T) {
	base := ContractSnapshotWithIndexCapabilities(false, false)
	full := ContractSnapshotWithIndexCapabilities(false, true)
	if RuntimeIndexContractStale(base, false, false) || RuntimeIndexContractStale(full, false, true) {
		t.Fatal("matching index capabilities must stay current")
	}
	if !RuntimeIndexContractStale(base, false, true) || !RuntimeIndexContractStale(full, false, false) {
		t.Fatal("changing full value flow must require an index rebuild")
	}
	if !RuntimeIndexContractStale(ContractSnapshot(), false, false) {
		t.Fatal("missing index capability metadata must require a rebuild")
	}
	partial := ContractSnapshotWithIndexCapabilitiesAndStatus(false, true, FullValueFlowStatusPartial)
	if RuntimeIndexContractStale(partial, false, true) {
		t.Fatal("a published partial full-value-flow build must retain its enabled capability")
	}
	unknown := ContractSnapshotWithIndexCapabilitiesAndStatus(false, true, "unknown")
	if !RuntimeIndexContractStale(unknown, false, true) {
		t.Fatal("an unknown full-value-flow completion state must require a rebuild")
	}
}

func TestRuntimeDataflowContractDetectsBaseAndFullCapabilities(t *testing.T) {
	off := ContractSnapshotWithDataflowCapabilities(false, false, false)
	basic := ContractSnapshotWithDataflowCapabilities(false, true, false)
	full := ContractSnapshotWithDataflowCapabilities(false, true, true)
	if RuntimeDataflowContractStale(off, false, false, false) || RuntimeDataflowContractStale(basic, false, true, false) || RuntimeDataflowContractStale(full, false, true, true) {
		t.Fatal("matching dataflow capabilities must stay current")
	}
	if !RuntimeDataflowContractStale(off, false, true, false) || !RuntimeDataflowContractStale(basic, false, false, false) || !RuntimeDataflowContractStale(basic, false, true, true) {
		t.Fatal("changing base or full dataflow capability must require an index rebuild")
	}
}

// TestContractRejectsMalformedAndPreviousLexicalIdentity exercises rebuild boundaries.
func TestContractRejectsMalformedAndPreviousLexicalIdentity(t *testing.T) {
	for _, tc := range []struct{ name, stored string }{
		{"empty", ""}, {"malformed", "{"}, {"missing", "{}"},
		{"trailing object", ContractSnapshot() + " {}"},
		{"trailing garbage", ContractSnapshot() + " invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !ContractStale(tc.stored) || !RuntimeContractStale(tc.stored, false) {
				t.Fatal("invalid analysis identity was accepted")
			}
		})
	}
	previous := currentMetadata()
	previous.ParserContractRevision = 37
	previous.ResolverRuleRevision = 39
	wire, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if !ContractStale(string(wire)) {
		t.Fatal("previous lexical wire identity was accepted")
	}
}

// TestKotlinImportResolverRevisionRejectsPriorGraph invalidates cached decisions from the blocked-alias rule.
func TestKotlinImportResolverRevisionRejectsPriorGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ResolverRuleRevision = 40
	wire, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if !ContractStale(string(wire)) {
		t.Fatal("previous import resolution rule was accepted")
	}
}

// TestCSharpLexicalProducerRevisionRejectsPriorGraph requires rebuilding files without lexical facts.
func TestCSharpLexicalProducerRevisionRejectsPriorGraph(t *testing.T) {
	previous := currentMetadata()
	previous.ExtractorRevisions["csharp"] = 34
	wire, err := json.Marshal(previous)
	if err != nil {
		t.Fatal(err)
	}
	if !ContractStale(string(wire)) {
		t.Fatal("C# extractor without lexical facts was accepted")
	}
}

// TestCSharpConsumerRevisionsRejectPriorGraph invalidates graphs without exact callable owners and lookup gates.
func TestCSharpConsumerRevisionsRejectPriorGraph(t *testing.T) {
	for _, field := range []string{"parser", "resolver"} {
		previous := currentMetadata()
		if field == "parser" {
			previous.ParserContractRevision = 38
		} else {
			previous.ResolverRuleRevision = 41
		}
		wire, err := json.Marshal(previous)
		if err != nil {
			t.Fatal(err)
		}
		if !ContractStale(string(wire)) {
			t.Fatalf("previous C# %s identity was accepted", field)
		}
	}
}

// TestRevisionSnapshotsAreDetached protects stored identities from mutable extractor maps.
func TestRevisionSnapshotsAreDetached(t *testing.T) {
	first := Current(1)
	before := first.CacheKey()
	first.ExtractorRevisions["java"] = 0
	if before == first.CacheKey() {
		t.Fatal("changed extractor identity did not change the cache key")
	}
	if second := Current(1); before != second.CacheKey() {
		t.Fatal("mutating a returned revision changed the authoritative contract")
	}
}
