package qualitybaseline

import (
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

func TestEvaluateSemanticModes(t *testing.T) {
	expected := Expectations{
		ConfirmedRelations: []string{"handler->parse"},
		PotentialRelations: []string{"parse->sink"},
		SourceSinkPaths:    []string{"handler>parse>sink"},
	}
	tests := []struct {
		name     string
		mode     AnalysisMode
		observed Observation
		want     Metrics
	}{
		{
			name: "semantic disabled preserves potential relation",
			mode: SemanticDisabled,
			observed: Observation{
				ConfirmedRelations: []string{"handler->parse"},
				PotentialRelations: []string{"parse->sink"},
				SourceSinkPaths:    []string{"handler>parse>sink"},
			},
			want: perfectMetrics(SemanticDisabled, 1, 2, 1),
		},
		{
			name: "semantic enabled confirms target without losing path",
			mode: SemanticEnabled,
			observed: Observation{
				ConfirmedRelations: []string{"handler->parse", "parse->sink"},
				SourceSinkPaths:    []string{"handler>parse>sink"},
			},
			want: Metrics{
				Mode:                  SemanticEnabled,
				Confirmed:             Ratio{Expected: 1, Observed: 2, Matched: 1, Precision: 0.5, Recall: 1},
				ConfirmedAndPotential: Ratio{Expected: 2, Observed: 2, Matched: 2, Precision: 1, Recall: 1},
				SourceSink:            Ratio{Expected: 1, Observed: 1, Matched: 1, Precision: 1, Recall: 1},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Evaluate(test.mode, expected, test.observed)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("Evaluate() = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestEvaluateDeduplicatesIdentities(t *testing.T) {
	metrics := Evaluate(SemanticDisabled,
		Expectations{ConfirmedRelations: []string{"a", "a"}},
		Observation{ConfirmedRelations: []string{"a", "a", "b"}},
	)
	want := Ratio{Expected: 1, Observed: 2, Matched: 1, Precision: 0.5, Recall: 1}
	if metrics.Confirmed != want {
		t.Fatalf("Confirmed = %#v, want %#v", metrics.Confirmed, want)
	}
}

func TestSummarizeCandidates(t *testing.T) {
	result := graphquery.CallPathResult{
		PotentialPaths: []graphquery.PotentialPath{
			{CandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "a"}, {CandidateID: "b"}}},
			{CandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: "c"}}},
		},
		Stats: graphquery.QueryStats{
			CandidateBranches: 3,
			VisitedStates:     7,
			TraversedEdges:    9,
			UnresolvedEdges:   2,
			TruncationReasons: []string{"scan_budget", "max_states"},
		},
	}
	want := CandidateStats{
		Boundaries: 2, Candidates: 3, MaxCandidates: 2, CandidateBranches: 3,
		VisitedStates: 7, TraversedEdges: 9, UnresolvedEdges: 2,
		TruncationReasons: []string{"max_states", "scan_budget"},
	}
	if got := SummarizeCandidates(result); !reflect.DeepEqual(got, want) {
		t.Fatalf("SummarizeCandidates() = %#v, want %#v", got, want)
	}
}

func TestEvaluateOriginCalibration(t *testing.T) {
	labels := []OriginLabel{
		{Language: "lsp", EdgeKind: "calls", Origin: basetypes.OriginLSPResolved, Expected: true, Observed: true},
		{Origin: basetypes.OriginTextMatched, Expected: true, Observed: false, BoundaryExpected: true, BoundaryObserved: true},
		{Origin: basetypes.OriginSpeculative, Expected: false, Observed: true},
	}
	got := EvaluateOriginCalibration(labels)
	want := OriginCalibration{Samples: 3, Expected: 2, Observed: 2, TruePositive: 1, FalsePositive: 1, FalseNegative: 1, Precision: 0.5, Recall: 0.5}
	if got.Samples != want.Samples || got.Expected != want.Expected || got.Observed != want.Observed || got.TruePositive != want.TruePositive || got.FalsePositive != want.FalsePositive || got.FalseNegative != want.FalseNegative || got.Precision != want.Precision || got.Recall != want.Recall {
		t.Fatalf("calibration = %#v, want summary %#v", got, want)
	}
	if got.ByOrigin[basetypes.OriginSpeculative].FalsePositive != 1 || got.ByOrigin[basetypes.OriginTextMatched].FalseNegative != 1 {
		t.Fatalf("calibration bands = %#v", got.ByOrigin)
	}
	if got.ByOrigin[basetypes.OriginSpeculative].CalibrationError != -0.2 {
		t.Fatalf("speculative calibration error = %v, want -0.2", got.ByOrigin[basetypes.OriginSpeculative].CalibrationError)
	}
	band := got.ByOrigin[basetypes.OriginSpeculative]
	if band.ScoreGap != -0.2 || band.AbsoluteCalibrationError != 0.2 {
		t.Fatalf("speculative calibration error fields = %#v", band)
	}
	if got.BoundaryExpected != 1 || got.BoundaryObserved != 1 || got.BoundaryRecall != 1 {
		t.Fatalf("boundary calibration = %#v", got)
	}
	if got.ByLanguage["lsp"] != (CalibrationStats{Samples: 1, Expected: 1, Observed: 1, TruePositive: 1, Precision: 1, Recall: 1}) {
		t.Fatalf("language calibration = %#v", got.ByLanguage)
	}
	if err := ValidateOriginCalibration(got); err != nil {
		t.Fatalf("ValidateOriginCalibration: %v", err)
	}
}

func TestLoadAndEvaluateOriginLabelDataset(t *testing.T) {
	data := []byte(`{
  "version": 1,
  "name": "unit",
  "description": "unit dataset",
  "samples": [{
    "id": "go-call",
    "language": "go",
    "edge_kind": "calls",
    "origin": "ast_resolved",
    "expected": true,
    "observed": true
  }]
}`)
	dataset, err := LoadOriginLabelDataset(data)
	if err != nil {
		t.Fatalf("LoadOriginLabelDataset: %v", err)
	}
	calibration, err := EvaluateOriginLabelDataset(dataset)
	if err != nil {
		t.Fatalf("EvaluateOriginLabelDataset: %v", err)
	}
	if calibration.ByEdgeKind["calls"].Recall != 1 || calibration.ByResolverReason["unspecified"].Precision != 1 {
		t.Fatalf("dimension calibration = %#v", calibration)
	}
}

func TestLoadOriginLabelDatasetRejectsDuplicates(t *testing.T) {
	data := []byte(`{
  "version": 1,
  "name": "unit",
  "samples": [
    {"id":"same","language":"go","edge_kind":"calls","origin":"unknown","expected":false,"observed":false},
    {"id":"same","language":"go","edge_kind":"calls","origin":"unknown","expected":false,"observed":false}
  ]
}`)
	if _, err := LoadOriginLabelDataset(data); err == nil {
		t.Fatal("duplicate sample IDs must fail validation")
	}
}

func TestLoadRealProjectOriginLabelRequiresEvidence(t *testing.T) {
	data := []byte(`{
  "version": 1,
  "name": "real",
  "dataset_type": "real_project",
  "samples": [{
    "id":"missing-evidence",
    "language":"go",
    "edge_kind":"calls",
    "origin":"ast_resolved",
    "expected":true,
    "observed":true
  }]
}`)
	if _, err := LoadOriginLabelDataset(data); err == nil {
		t.Fatal("real project labels without provenance must fail validation")
	}
}

func TestEvaluateObservedOriginCalibrationMatchesExactTargets(t *testing.T) {
	dataset := OriginLabelDataset{
		Version: 1, Name: "real", DatasetType: "real_project",
		Samples: []OriginLabel{
			{ID: "hit", Language: "go", EdgeKind: "calls", Origin: basetypes.OriginASTResolved, Expected: true, Repository: "repo", Commit: "abc", SourceFile: "main.go", SourceLine: 10, ExpectedTarget: "target"},
			{ID: "miss", Language: "java", EdgeKind: "calls", Origin: basetypes.OriginASTInferredFallback, Expected: true, Repository: "repo", Commit: "abc", SourceFile: "App.java", SourceLine: 20, ExpectedTarget: "expected"},
		},
	}
	observed := []ObservedRelation{{SourceFile: "main.go", SourceLine: 10, EdgeKind: "calls", Target: "target", Origin: basetypes.OriginASTResolved}}
	calibration, err := EvaluateObservedOriginCalibration(dataset, observed)
	if err != nil {
		t.Fatalf("EvaluateObservedOriginCalibration: %v", err)
	}
	if calibration.TruePositive != 1 || calibration.FalseNegative != 1 || calibration.Recall != 0.5 {
		t.Fatalf("automatic calibration = %#v", calibration)
	}
}

func TestEmbeddedOriginLabelDataset(t *testing.T) {
	dataset, err := LoadEmbeddedOriginLabelDataset()
	if err != nil {
		t.Fatalf("LoadEmbeddedOriginLabelDataset: %v", err)
	}
	calibration, err := EvaluateOriginLabelDataset(dataset)
	if err != nil {
		t.Fatalf("EvaluateOriginLabelDataset: %v", err)
	}
	if len(dataset.Samples) != 11 || calibration.Expected != 7 || calibration.Observed != 7 {
		t.Fatalf("embedded baseline = samples:%d calibration:%#v", len(dataset.Samples), calibration)
	}
	if calibration.ByLanguage[basetypes.LanguageGo].Recall != 1 {
		t.Fatalf("Go baseline recall = %v, want 1", calibration.ByLanguage[basetypes.LanguageGo].Recall)
	}
	if calibration.ByLanguage[basetypes.LanguageKotlin].Recall != 1 {
		t.Fatalf("Kotlin baseline recall = %v, want 1", calibration.ByLanguage[basetypes.LanguageKotlin].Recall)
	}
}

func TestValidateOriginCalibrationRejectsUnknownOrigin(t *testing.T) {
	calibration := OriginCalibration{ByOrigin: map[string]OriginCalibrationBand{"made_up": {Origin: "made_up"}}}
	if err := ValidateOriginCalibration(calibration); err == nil {
		t.Fatal("unknown origin must fail calibration validation")
	}
	known := OriginCalibration{ByOrigin: map[string]OriginCalibrationBand{basetypes.OriginUnknown: {Origin: basetypes.OriginUnknown, Score: 0}}}
	if err := ValidateOriginCalibration(known); err != nil {
		t.Fatalf("OriginUnknown is a valid calibration origin: %v", err)
	}
}

func perfectMetrics(mode AnalysisMode, confirmed, combined, paths int) Metrics {
	return Metrics{
		Mode:                  mode,
		Confirmed:             Ratio{Expected: confirmed, Observed: confirmed, Matched: confirmed, Precision: 1, Recall: 1},
		ConfirmedAndPotential: Ratio{Expected: combined, Observed: combined, Matched: combined, Precision: 1, Recall: 1},
		SourceSink:            Ratio{Expected: paths, Observed: paths, Matched: paths, Precision: 1, Recall: 1},
	}
}
