package hotspot

import (
	"math"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	// ScoreVersion identifies the external-call damping policy.
	ScoreVersion = "v2"
	// Formula describes the exact ranking formula; raw fan-out is unchanged.
	Formula = "score = 2*fan_in + project_fan_out + unknown_fan_out + min(log2(1+external_fan_out),3) + 5*entrypoint_reachable"
)

// Score returns additive contributions without rounding before ranking.
func Score(metric Metrics, entry bool) (float64, []toolscontract.HotspotFactorDetail) {
	entryValue := 0.0
	if entry {
		entryValue = 1
	}
	externalValue := float64(metric.ExternalFanOut)
	externalContribution := min(math.Log2(1+externalValue), 3)
	details := []toolscontract.HotspotFactorDetail{
		{Name: "fan_in", Value: float64(metric.FanIn), Weight: 2, Contribution: 2 * float64(metric.FanIn)},
		{Name: "project_fan_out", Value: float64(metric.ProjectFanOut), Weight: 1, Contribution: float64(metric.ProjectFanOut)},
		{Name: "unknown_fan_out", Value: float64(metric.UnknownFanOut), Weight: 1, Contribution: float64(metric.UnknownFanOut)},
		{Name: "external_fan_out", Value: externalValue, Weight: 1, Transform: "min(log2(1+value),3)", Contribution: externalContribution},
		{Name: "entrypoint_reachable", Value: entryValue, Weight: 5, Contribution: 5 * entryValue},
	}
	score := 0.0
	for _, detail := range details {
		score += detail.Contribution
	}
	return score, details
}
