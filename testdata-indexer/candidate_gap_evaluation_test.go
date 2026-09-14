package testdata_indexer_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/resolver/quality"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/externalapi"
)

type candidateGapFixtureReport struct {
	Fixture string                     `json:"fixture"`
	Report  quality.CandidateGapReport `json:"report"`
}

type candidateGapExpectation struct {
	Version      int                        `json:"version"`
	FixtureCount int                        `json:"fixture_count"`
	Aggregate    quality.CandidateGapReport `json:"aggregate"`
}

// TestIndexer_CandidateGapEvaluation fixes the P2 decision metrics over the candidate regression suite.
func TestIndexer_CandidateGapEvaluation(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping multi-project candidate-gap evaluation in short mode")
	}
	fixtures := candidateGapFixtures(t)
	expected := loadCandidateGapExpectation(t)
	require.Len(t, fixtures, expected.FixtureCount)
	reports := make([]candidateGapFixtureReport, 0, len(fixtures))
	var all []quality.CandidateGapObservation
	for _, fixture := range fixtures {
		t.Run(filepath.ToSlash(fixture), func(t *testing.T) {
			edges, nodes, _, _, _, failed, _, _ := indexerRun(t, fixture)
			require.Zero(t, failed)
			observations := candidateGapObservations(fixture, edges, nodes)
			report := quality.AnalyzeCandidateGaps(observations)
			requireCandidateLimitContract(t, edges)
			reports = append(reports, candidateGapFixtureReport{Fixture: filepath.ToSlash(fixture), Report: report})
			all = append(all, observations...)
		})
	}
	aggregate := quality.AnalyzeCandidateGaps(all)
	t.Logf("candidate_gap total_calls=%d no_candidate=%d by_language=%v third_party_missing=%d critical_missing=%d controlled_branches=%d controlled_overflow=%d labeled_branches=%d false_positive_rate=%.3f",
		aggregate.TotalCalls, aggregate.NoCandidateCalls, aggregate.NoCandidateByLanguage, aggregate.ThirdPartyBindingMissing,
		aggregate.CriticalPathThirdPartyMissing, aggregate.ControlledCandidateBranches, aggregate.ControlledCandidateOverflowCalls,
		aggregate.ControlledLabeledBranches, aggregate.ControlledFalsePositiveRate())
	require.Equal(t, expected.Aggregate, aggregate, "candidate-gap baseline changed; inspect the generated report")
	writeCandidateGapReport(t, reports, aggregate)
}

// candidateGapFixtures returns the stable multi-project regression suite.
func candidateGapFixtures(t *testing.T) []string {
	t.Helper()
	fixtures := []string{
		otherFixturePath("candidate-resolution", "python"),
		otherFixturePath("candidate-resolution", "typescript"),
		otherFixturePath("go-internal-access", "allowed"),
		otherFixturePath("go-internal-access", "internal-underscore"),
		otherFixturePath("go-internal-access", "nested-rejected"),
		otherFixturePath("go-internal-access", "sibling-rejected"),
		otherFixturePath("build-identity-multi-project", "csharp", "service"),
		otherFixturePath("build-identity-multi-project", "csharp", "tests"),
		otherFixturePath("build-identity-multi-project", "kotlin", "service"),
		otherFixturePath("build-identity-multi-project", "kotlin", "tests"),
		otherFixturePath("go-routemap-multilevel"),
		otherFixturePath("go-routemap-single-file-hierarchy"),
		easyFixturePath("go"),
	}
	visibility, err := os.ReadDir(otherFixturePath("callable-visibility"))
	require.NoError(t, err)
	for _, entry := range visibility {
		if entry.IsDir() {
			fixtures = append(fixtures, otherFixturePath("callable-visibility", entry.Name()))
		}
	}
	sort.Strings(fixtures)
	return fixtures
}

// loadCandidateGapExpectation reads the machine-readable baseline.
func loadCandidateGapExpectation(t *testing.T) candidateGapExpectation {
	t.Helper()
	raw, err := os.ReadFile(otherFixturePath("codeindex-testdata-indexer", "candidate_gap_expectations.json"))
	require.NoError(t, err)
	var expected candidateGapExpectation
	require.NoError(t, json.Unmarshal(raw, &expected))
	require.Equal(t, 1, expected.Version)
	require.Positive(t, expected.FixtureCount)
	return expected
}

// candidateGapObservations derives diagnostic inputs from indexed graph facts.
func candidateGapObservations(fixture string, edges []*basetypes.Edge, nodes []*basetypes.Node) []quality.CandidateGapObservation {
	byID := make(map[string]*basetypes.Node, len(nodes))
	for _, node := range nodes {
		if node != nil {
			byID[node.ID] = node
		}
	}
	result := make([]quality.CandidateGapObservation, 0)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		language := basetypes.ToNodeFromID(edge.To).Language
		if source := byID[edge.From]; language == "" && source != nil {
			language = source.Language
		}
		matches := controlledCatalogMatchCount(edge, language)
		accessBoundaryFixture := strings.Contains(filepath.ToSlash(fixture), "/go-internal-access/")
		result = append(result, quality.CandidateGapObservation{
			Language: language, Edge: edge,
			MissingThirdPartyBinding: matches > 0 && basetypes.IsExternalModuleClass(edge.TargetModuleClass),
			ControlledCatalogMatches: matches, ControlledExpectationKnown: accessBoundaryFixture,
			CriticalPathKnown: accessBoundaryFixture,
		})
	}
	return result
}

// controlledCatalogMatchCount estimates bounded P2 branches without changing resolution.
func controlledCatalogMatchCount(edge *basetypes.Edge, language string) int {
	target := basetypes.ToNodeFromID(edge.To)
	name := target.Method
	if name == "" {
		name = target.Name
	}
	seen := make(map[string]struct{})
	if importPath := candidateGapMetaString(edge, basetypes.MetaImportPath); importPath != "" {
		if function, ok := externalapi.LookupFunction(language, importPath, name); ok && externalapi.ArityCompatible(function.ArgCount, edge.ArgCount) {
			seen[function.PackagePath+"\x00"+function.Name] = struct{}{}
		}
	}
	for _, candidate := range externalapi.FindReceiverMethodCandidatesByName(language, name) {
		method := candidate.Method
		if externalapi.ArityCompatible(method.ArgCount, edge.ArgCount) {
			seen[method.PackagePath+"\x00"+method.ReceiverType+"\x00"+method.Name] = struct{}{}
		}
	}
	return len(seen)
}

// candidateGapMetaString reads one optional string metadata value.
func candidateGapMetaString(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, _ := edge.Meta[key].(string)
	return value
}

// requireCandidateLimitContract verifies persisted candidate overflow semantics.
func requireCandidateLimitContract(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		evidence, err := basetypes.DecodeCandidateEvidence(edge.Meta[basetypes.MetaCandidateEvidence])
		require.NoError(t, err)
		require.LessOrEqual(t, len(evidence), basetypes.DefaultPersistedCandidateLimit)
		if truncated, _ := edge.Meta[basetypes.MetaCandidateTruncated].(bool); truncated {
			require.Empty(t, evidence)
		}
	}
}

// writeCandidateGapReport writes a diagnostic artifact outside tracked fixtures.
func writeCandidateGapReport(t *testing.T, reports []candidateGapFixtureReport, aggregate quality.CandidateGapReport) {
	t.Helper()
	payload := struct {
		Fixtures  []candidateGapFixtureReport `json:"fixtures"`
		Aggregate quality.CandidateGapReport  `json:"aggregate"`
	}{Fixtures: reports, Aggregate: aggregate}
	raw, err := json.MarshalIndent(payload, "", "  ")
	require.NoError(t, err)
	outDir := filepath.Join(indexerGoRepoRootDir(t), "testdata-indexer-results")
	require.NoError(t, os.MkdirAll(outDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "candidate-gap-evaluation.json"), raw, 0o644))
}
