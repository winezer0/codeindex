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

func perfectMetrics(mode AnalysisMode, confirmed, combined, paths int) Metrics {
	return Metrics{
		Mode:                  mode,
		Confirmed:             Ratio{Expected: confirmed, Observed: confirmed, Matched: confirmed, Precision: 1, Recall: 1},
		ConfirmedAndPotential: Ratio{Expected: combined, Observed: combined, Matched: combined, Precision: 1, Recall: 1},
		SourceSink:            Ratio{Expected: paths, Observed: paths, Matched: paths, Precision: 1, Recall: 1},
	}
}
