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
	for _, language := range []string{"cpp", "csharp", "go", "java", "javascript", "kotlin", "php", "python", "rust", "typescript"} {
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
