package qualitybaseline

import (
	"fmt"
	"sort"
	"strings"

	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

// ChainHop identifies one ordered relation in a labelled chain.
type ChainHop struct {
	From           string             `json:"from"`
	To             string             `json:"to"`
	Kind           basetypes.EdgeKind `json:"kind"`
	Origin         string             `json:"origin,omitempty"`
	ResolverReason string             `json:"resolver_reason,omitempty"`
	Speculative    bool               `json:"speculative,omitempty"`
}

// ChainLabel records the expected and observed state of one generated chain.
type ChainLabel struct {
	ID           string     `json:"id"`
	Language     string     `json:"language"`
	Expected     bool       `json:"expected"`
	Observed     bool       `json:"observed"`
	ExpectedHops []ChainHop `json:"expected_hops,omitempty"`
	ObservedHops []ChainHop `json:"observed_hops,omitempty"`
}

// ObservedChainPath associates a query result with a reviewed chain sample.
type ObservedChainPath struct {
	ID   string              `json:"id"`
	Path graphquery.CallPath `json:"path"`
}

// ChainCalibrationStats summarizes chain and hop quality for one dimension.
type ChainCalibrationStats struct {
	Samples            int     `json:"samples"`
	ExpectedChains     int     `json:"expected_chains"`
	ObservedChains     int     `json:"observed_chains"`
	TruePositive       int     `json:"true_positive"`
	FalsePositive      int     `json:"false_positive"`
	FalseNegative      int     `json:"false_negative"`
	ExpectedHops       int     `json:"expected_hops"`
	ObservedHops       int     `json:"observed_hops"`
	HopTruePositive    int     `json:"hop_true_positive"`
	HopFalsePositive   int     `json:"hop_false_positive"`
	HopFalseNegative   int     `json:"hop_false_negative"`
	ExactPathMatches   int     `json:"exact_path_matches"`
	MetadataViolations int     `json:"metadata_violations"`
	Precision          float64 `json:"precision"`
	Recall             float64 `json:"recall"`
	HopPrecision       float64 `json:"hop_precision"`
	HopRecall          float64 `json:"hop_recall"`
	ExactPathRate      float64 `json:"exact_path_rate"`
}

// ChainCalibration summarizes chain existence, hop accuracy, and metadata quality.
type ChainCalibration struct {
	ChainCalibrationStats
	ByLanguage map[string]ChainCalibrationStats `json:"by_language,omitempty"`
}

// ChainHopFromEdge converts persisted edge evidence into a chain label hop.
func ChainHopFromEdge(edge *basetypes.Edge) ChainHop {
	if edge == nil {
		return ChainHop{}
	}
	return ChainHop{
		From: edge.From, To: edge.To, Kind: edge.Kind, Origin: edge.Origin,
		ResolverReason: edgeStringMeta(edge, basetypes.MetaResolverReason),
		Speculative:    edgeBoolMeta(edge, basetypes.MetaSpeculative),
	}
}

// ChainHopsFromCallPath converts a generated call path into ordered hop evidence.
func ChainHopsFromCallPath(path graphquery.CallPath) []ChainHop {
	hops := make([]ChainHop, 0, len(path.Edges))
	for _, edge := range path.Edges {
		hops = append(hops, ChainHopFromEdge(edge))
	}
	return hops
}

// EvaluateChainCalibration computes exact path and per-hop quality metrics.
func EvaluateChainCalibration(labels []ChainLabel) ChainCalibration {
	result := ChainCalibration{ByLanguage: make(map[string]ChainCalibrationStats)}
	for _, label := range labels {
		updateChainStats(&result.ChainCalibrationStats, label)
		stats := result.ByLanguage[label.Language]
		updateChainStats(&stats, label)
		result.ByLanguage[label.Language] = stats
	}
	return result
}

// EvaluateObservedChainCalibration evaluates call paths returned by graphquery.
func EvaluateObservedChainCalibration(labels []ChainLabel, observed []ObservedChainPath) (ChainCalibration, error) {
	if err := ValidateChainLabels(labels); err != nil {
		return ChainCalibration{}, err
	}
	paths := make(map[string]graphquery.CallPath, len(observed))
	for _, item := range observed {
		if item.ID == "" {
			return ChainCalibration{}, fmt.Errorf("observed chain path has empty id")
		}
		if _, exists := paths[item.ID]; exists {
			return ChainCalibration{}, fmt.Errorf("duplicate observed chain path %q", item.ID)
		}
		paths[item.ID] = item.Path
	}
	resolved := make([]ChainLabel, 0, len(labels))
	for _, label := range labels {
		observedPath, exists := paths[label.ID]
		label.Observed = exists && len(observedPath.Edges) > 0
		if exists {
			label.ObservedHops = ChainHopsFromCallPath(observedPath)
		}
		resolved = append(resolved, label)
	}
	return EvaluateChainCalibration(resolved), nil
}

// ValidateChainLabels checks the structural integrity of labelled chains.
func ValidateChainLabels(labels []ChainLabel) error {
	seen := make(map[string]struct{}, len(labels))
	for _, label := range labels {
		if label.ID == "" || label.Language == "" {
			return fmt.Errorf("chain label has incomplete identity: %q", label.ID)
		}
		if _, exists := seen[label.ID]; exists {
			return fmt.Errorf("duplicate chain label %q", label.ID)
		}
		seen[label.ID] = struct{}{}
		if label.Expected && len(label.ExpectedHops) == 0 {
			return fmt.Errorf("chain label %q expects a non-empty path", label.ID)
		}
		if label.Observed && len(label.ObservedHops) == 0 {
			return fmt.Errorf("chain label %q observes a non-empty path", label.ID)
		}
		for _, hop := range append(append([]ChainHop{}, label.ExpectedHops...), label.ObservedHops...) {
			if hop.From == "" || hop.To == "" || hop.Kind == "" {
				return fmt.Errorf("chain label %q has incomplete hop", label.ID)
			}
			if hop.Origin != "" && !knownOrigin(hop.Origin) {
				return fmt.Errorf("chain label %q has unknown origin %q", label.ID, hop.Origin)
			}
		}
	}
	return nil
}

// SortedChainLanguages returns deterministic language groups for reporting.
func (calibration ChainCalibration) SortedChainLanguages() []string {
	result := make([]string, 0, len(calibration.ByLanguage))
	for language := range calibration.ByLanguage {
		result = append(result, language)
	}
	sort.Strings(result)
	return result
}

func updateChainStats(stats *ChainCalibrationStats, label ChainLabel) {
	stats.Samples++
	updateStats(&stats.ExpectedChains, &stats.ObservedChains, &stats.TruePositive, &stats.FalsePositive, &stats.FalseNegative, label.Expected, label.Observed)
	if label.Expected {
		stats.ExpectedHops += len(label.ExpectedHops)
	}
	if label.Observed {
		stats.ObservedHops += len(label.ObservedHops)
	}
	tP, fP, fN := compareHops(label.ExpectedHops, label.ObservedHops)
	stats.HopTruePositive += tP
	stats.HopFalsePositive += fP
	stats.HopFalseNegative += fN
	if label.Expected && label.Observed && equalHops(label.ExpectedHops, label.ObservedHops) {
		stats.ExactPathMatches++
	}
	for _, hop := range label.ObservedHops {
		if hop.Origin == "" || lowConfidenceMetadataMissing(hop) {
			stats.MetadataViolations++
		}
	}
	stats.Precision = ratio(stats.TruePositive, stats.ObservedChains)
	stats.Recall = ratio(stats.TruePositive, stats.ExpectedChains)
	stats.HopPrecision = ratio(stats.HopTruePositive, stats.ObservedHops)
	stats.HopRecall = ratio(stats.HopTruePositive, stats.ExpectedHops)
	stats.ExactPathRate = ratio(stats.ExactPathMatches, stats.ExpectedChains)
}

func compareHops(expected, observed []ChainHop) (int, int, int) {
	expectedCounts := hopCounts(expected)
	observedCounts := hopCounts(observed)
	truePositive := 0
	for key, count := range expectedCounts {
		if observedCounts[key] < count {
			truePositive += observedCounts[key]
			continue
		}
		truePositive += count
	}
	return truePositive, len(observed) - truePositive, len(expected) - truePositive
}

func hopCounts(hops []ChainHop) map[string]int {
	counts := make(map[string]int, len(hops))
	for _, hop := range hops {
		counts[hopKey(hop)]++
	}
	return counts
}

func hopKey(hop ChainHop) string {
	return strings.Join([]string{hop.From, hop.To, string(hop.Kind)}, "\x00")
}

func equalHops(expected, observed []ChainHop) bool {
	if len(expected) != len(observed) {
		return false
	}
	for index := range expected {
		if hopKey(expected[index]) != hopKey(observed[index]) {
			return false
		}
	}
	return true
}

func lowConfidenceMetadataMissing(hop ChainHop) bool {
	score := basetypes.OriginScore(hop.Origin)
	return score > 0 && score <= basetypes.OriginScore(basetypes.OriginASTInferredFallback) && !hop.Speculative && hop.ResolverReason == ""
}

func edgeStringMeta(edge *basetypes.Edge, key string) string {
	if edge == nil || edge.Meta == nil {
		return ""
	}
	value, ok := edge.Meta[key].(string)
	if !ok {
		return ""
	}
	return value
}

func edgeBoolMeta(edge *basetypes.Edge, key string) bool {
	if edge == nil || edge.Meta == nil {
		return false
	}
	value, ok := edge.Meta[key].(bool)
	return ok && value
}
