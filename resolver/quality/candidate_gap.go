package quality

import (
	"fmt"

	"github.com/winezer0/parser/basetypes"
)

// CandidateGapObservation describes one indexed call and an offline controlled-catalog probe.
type CandidateGapObservation struct {
	Language                   string
	Edge                       *basetypes.Edge
	CriticalPathKnown          bool
	OnCriticalPath             bool
	MissingThirdPartyBinding   bool
	ControlledCatalogMatches   int
	ControlledExpectationKnown bool
	ExpectedControlledMatches  int
}

// CandidateGapReport quantifies unresolved calls and the estimated cost of P2 recall.
type CandidateGapReport struct {
	TotalCalls                       int            `json:"total_calls"`
	NoCandidateCalls                 int            `json:"no_candidate_calls"`
	NoCandidateByLanguage            map[string]int `json:"no_candidate_by_language"`
	ThirdPartyBindingMissing         int            `json:"third_party_binding_missing"`
	CriticalPathNoCandidate          int            `json:"critical_path_no_candidate"`
	CriticalPathThirdPartyMissing    int            `json:"critical_path_third_party_missing"`
	CriticalPathLabeledCalls         int            `json:"critical_path_labeled_calls"`
	ControlledRecallableCalls        int            `json:"controlled_recallable_calls"`
	ControlledCandidateBranches      int            `json:"controlled_candidate_branches"`
	ControlledExpectedBranches       int            `json:"controlled_expected_branches"`
	ControlledLabeledBranches        int            `json:"controlled_labeled_branches"`
	ControlledFalsePositiveBranches  int            `json:"controlled_false_positive_branches"`
	ControlledCandidateOverflowCalls int            `json:"controlled_candidate_overflow_calls"`
}

// CandidateGapThresholds defines deterministic candidate-quality gates.
type CandidateGapThresholds struct {
	MaxIncorrectResolved           int
	MaxControlledOverflowRate      float64
	MaxControlledFalsePositiveRate float64
}

// AnalyzeCandidateGaps builds a stable report without changing graph facts.
func AnalyzeCandidateGaps(observations []CandidateGapObservation) CandidateGapReport {
	report := CandidateGapReport{NoCandidateByLanguage: make(map[string]int)}
	for _, observation := range observations {
		if observation.Edge == nil || observation.Edge.Kind != basetypes.EdgeCalls {
			continue
		}
		report.TotalCalls++
		if basetypes.IsResolvedTarget(observation.Edge.To) || len(orderedCandidateIDs(observation.Edge)) > 0 {
			continue
		}
		report.addGap(observation)
	}
	return report
}

// addGap adds one unresolved call without persisted candidates.
func (report *CandidateGapReport) addGap(observation CandidateGapObservation) {
	report.NoCandidateCalls++
	report.NoCandidateByLanguage[observation.Language]++
	if observation.MissingThirdPartyBinding {
		report.ThirdPartyBindingMissing++
	}
	if observation.CriticalPathKnown {
		report.CriticalPathLabeledCalls++
	}
	if observation.CriticalPathKnown && observation.OnCriticalPath {
		report.CriticalPathNoCandidate++
		if observation.MissingThirdPartyBinding {
			report.CriticalPathThirdPartyMissing++
		}
	}
	matches := max(observation.ControlledCatalogMatches, 0)
	report.ControlledCandidateBranches += matches
	if observation.ControlledExpectationKnown {
		expected := min(max(observation.ExpectedControlledMatches, 0), matches)
		if expected > 0 {
			report.ControlledRecallableCalls++
		}
		report.ControlledLabeledBranches += matches
		report.ControlledExpectedBranches += expected
		report.ControlledFalsePositiveBranches += matches - expected
	}
	if matches > basetypes.DefaultPersistedCandidateLimit {
		report.ControlledCandidateOverflowCalls++
	}
}

// ThirdPartyMissingRate returns the share of no-candidate calls caused by missing third-party binding.
func (report CandidateGapReport) ThirdPartyMissingRate() float64 {
	return ratio(report.ThirdPartyBindingMissing, report.NoCandidateCalls)
}

// ControlledOverflowRate returns the share of probed gaps that would exceed the candidate limit.
func (report CandidateGapReport) ControlledOverflowRate() float64 {
	return ratio(report.ControlledCandidateOverflowCalls, report.NoCandidateCalls)
}

// ControlledFalsePositiveRate returns the non-expected share of projected catalog branches.
func (report CandidateGapReport) ControlledFalsePositiveRate() float64 {
	return ratio(report.ControlledFalsePositiveBranches, report.ControlledLabeledBranches)
}

// ValidateCandidateGaps enforces accuracy and bounded-expansion quality gates.
func ValidateCandidateGaps(recall CandidateRecallReport, gaps CandidateGapReport, thresholds CandidateGapThresholds) error {
	if thresholds.MaxIncorrectResolved < 0 || !validRate(thresholds.MaxControlledOverflowRate) || !validRate(thresholds.MaxControlledFalsePositiveRate) {
		return fmt.Errorf("candidate quality thresholds must be non-negative and rates between 0 and 1")
	}
	if recall.IncorrectResolved > thresholds.MaxIncorrectResolved {
		return fmt.Errorf("incorrect resolved calls %d exceed maximum %d", recall.IncorrectResolved, thresholds.MaxIncorrectResolved)
	}
	if gaps.ControlledOverflowRate() > thresholds.MaxControlledOverflowRate {
		return fmt.Errorf("controlled candidate overflow rate %.3f exceeds maximum %.3f", gaps.ControlledOverflowRate(), thresholds.MaxControlledOverflowRate)
	}
	if gaps.ControlledFalsePositiveRate() > thresholds.MaxControlledFalsePositiveRate {
		return fmt.Errorf("controlled false-positive rate %.3f exceeds maximum %.3f", gaps.ControlledFalsePositiveRate(), thresholds.MaxControlledFalsePositiveRate)
	}
	return nil
}

// ratio returns a stable zero value when no observations exist.
func ratio(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
}

// validRate reports whether a threshold is a valid ratio.
func validRate(value float64) bool {
	return value >= 0 && value <= 1
}
