package indexer

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestIndexResultUsesClassifiedScopeRepairsOnly(t *testing.T) {
	data, err := json.Marshal(IndexResult{ScopeRepairStats: ScopeRepairStats{Nodes: 1, Edges: 2}})
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(data)
	if !strings.Contains(encoded, `"scope_repairs":{"nodes":1,"edges":2}`) || strings.Contains(encoded, "scope_repair_count") {
		t.Fatalf("scope repair JSON = %s", encoded)
	}
}

func TestQualitySummaryAggregatesFileStageAndDiagnostics(t *testing.T) {
	file := basetypes.NewFileQualitySummary("main.php", basetypes.LanguagePHP)
	file.AddStage(basetypes.StageReport{
		Stage: basetypes.StageFullValueFlow, Status: basetypes.StageStatusPartial, Truncated: true,
		Diagnostics:           []basetypes.StageDiagnostic{{Code: basetypes.DiagnosticCandidateBudget, Count: 2}},
		UnsupportedConstructs: []string{"dynamic_property"},
	})
	var summary QualitySummary
	summary.AddFile(file)
	if summary.FileStatuses[basetypes.StageStatusPartial] != 1 || summary.TruncatedFiles != 1 {
		t.Fatalf("file quality = %+v", summary)
	}
	if summary.StageStatuses[basetypes.StageFullValueFlow][basetypes.StageStatusPartial] != 1 {
		t.Fatalf("stage quality = %+v", summary.StageStatuses)
	}
	if summary.DiagnosticCounts[basetypes.DiagnosticCandidateBudget] != 2 || summary.UnsupportedConstructs["dynamic_property"] != 1 {
		t.Fatalf("diagnostic quality = %+v", summary)
	}
}
func TestQualitySummaryBoundsMergedDiagnosticSamples(t *testing.T) {
	var left, right QualitySummary
	for i := 0; i < maxQualityDiagnosticSamples; i++ {
		left.AddFile(qualityFileWithDiagnostic(fmt.Sprintf("left-%d.php", i)))
		right.AddFile(qualityFileWithDiagnostic(fmt.Sprintf("right-%d.php", i)))
	}
	left.Merge(right)
	if len(left.DiagnosticSamples) != maxQualityDiagnosticSamples {
		t.Fatalf("samples = %d, want %d", len(left.DiagnosticSamples), maxQualityDiagnosticSamples)
	}
	if left.DiagnosticCounts[basetypes.DiagnosticParseError] != 2*maxQualityDiagnosticSamples {
		t.Fatalf("diagnostic count = %d", left.DiagnosticCounts[basetypes.DiagnosticParseError])
	}
}
func qualityFileWithDiagnostic(path string) basetypes.FileQualitySummary {
	file := basetypes.NewFileQualitySummary(path, basetypes.LanguagePHP)
	file.AddStage(basetypes.StageReport{
		Stage: basetypes.StageParse, Status: basetypes.StageStatusPartial,
		Diagnostics: []basetypes.StageDiagnostic{{Code: basetypes.DiagnosticParseError}},
	})
	return file
}
