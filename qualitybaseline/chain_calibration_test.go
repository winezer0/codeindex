package qualitybaseline

import (
	"context"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/parser/basetypes"
)

func TestEvaluateChainCalibration(t *testing.T) {
	labels := []ChainLabel{
		{
			ID: "exact", Language: basetypes.LanguageGo, Expected: true, Observed: true,
			ExpectedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTResolved, ""), chainHop("b", "c", basetypes.OriginASTResolved, "")},
			ObservedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTResolved, ""), chainHop("b", "c", basetypes.OriginASTResolved, "")},
		},
		{
			ID: "wrong-target", Language: basetypes.LanguageJava, Expected: true, Observed: true,
			ExpectedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTResolved, ""), chainHop("b", "c", basetypes.OriginASTResolved, "")},
			ObservedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTResolved, ""), chainHop("b", "x", basetypes.OriginASTInferredFallback, "unresolved_target")},
		},
		{
			ID: "miss", Language: basetypes.LanguagePython, Expected: true, Observed: false,
			ExpectedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTInferredFallback, "unresolved_target")},
		},
		{
			ID: "false-positive", Language: basetypes.LanguageKotlin, Expected: false, Observed: true,
			ObservedHops: []ChainHop{chainHop("a", "x", basetypes.OriginSpeculative, "cross_file_or_dynamic")},
		},
		{
			ID: "metadata-violation", Language: basetypes.LanguageGo, Expected: true, Observed: true,
			ExpectedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTInferredFallback, "unresolved_target")},
			ObservedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTInferredFallback, "")},
		},
	}

	if err := ValidateChainLabels(labels); err != nil {
		t.Fatalf("ValidateChainLabels: %v", err)
	}
	got := EvaluateChainCalibration(labels)
	if got.TruePositive != 3 || got.FalsePositive != 1 || got.FalseNegative != 1 {
		t.Fatalf("chain counts = %+v", got.ChainCalibrationStats)
	}
	if got.HopTruePositive != 4 || got.HopFalsePositive != 2 || got.HopFalseNegative != 2 {
		t.Fatalf("hop counts = %+v", got.ChainCalibrationStats)
	}
	if got.ExactPathMatches != 2 || got.MetadataViolations != 1 {
		t.Fatalf("path metadata = %+v", got.ChainCalibrationStats)
	}
	if got.ByLanguage[basetypes.LanguageJava].HopRecall != 0.5 {
		t.Fatalf("Java hop recall = %v, want 0.5", got.ByLanguage[basetypes.LanguageJava].HopRecall)
	}
}

func TestValidateChainLabelsRejectsInvalidStructure(t *testing.T) {
	invalid := []ChainLabel{
		{ID: "duplicate", Language: basetypes.LanguageGo},
		{ID: "duplicate", Language: basetypes.LanguageGo},
	}
	if err := ValidateChainLabels(invalid); err == nil {
		t.Fatal("duplicate chain labels must fail validation")
	}
	invalid = []ChainLabel{{ID: "missing-hop", Language: basetypes.LanguageGo, Expected: true}}
	if err := ValidateChainLabels(invalid); err == nil {
		t.Fatal("expected chain without hops must fail validation")
	}
}

func TestEvaluateObservedChainCalibrationUsesQueryPaths(t *testing.T) {
	labels := []ChainLabel{
		{ID: "path", Language: basetypes.LanguageGo, Expected: true,
			ExpectedHops: []ChainHop{chainHop("a", "b", basetypes.OriginASTResolved, "")}},
	}
	edge := &basetypes.Edge{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved}
	calibration, err := EvaluateObservedChainCalibration(labels, []ObservedChainPath{{ID: "path", Path: graphquery.CallPath{Edges: []*basetypes.Edge{edge}}}})
	if err != nil {
		t.Fatalf("EvaluateObservedChainCalibration: %v", err)
	}
	if calibration.TruePositive != 1 || calibration.ExactPathMatches != 1 || calibration.HopRecall != 1 {
		t.Fatalf("observed chain calibration = %#v", calibration)
	}
}

func TestChainHopFromEdgePreservesProvenance(t *testing.T) {
	edge := &basetypes.Edge{
		From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginSpeculative,
		Meta: map[string]any{
			basetypes.MetaResolverReason: "cross_file_or_dynamic",
			basetypes.MetaSpeculative:    true,
		},
	}
	hop := ChainHopFromEdge(edge)
	if hop.From != "a" || hop.To != "b" || hop.Kind != basetypes.EdgeCalls || hop.ResolverReason != "cross_file_or_dynamic" || !hop.Speculative {
		t.Fatalf("hop = %+v", hop)
	}
	path := graphquery.CallPath{Edges: []*basetypes.Edge{edge}}
	hops := ChainHopsFromCallPath(path)
	if len(hops) != 1 || hops[0].To != "b" {
		t.Fatalf("path hops = %+v", hops)
	}
}

func TestValidateGraphInvariants(t *testing.T) {
	validNodes := []*basetypes.Node{{ID: "a"}, {ID: "b"}}
	validEdges := []*basetypes.Edge{{
		From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved,
	}}
	if report := ValidateGraphInvariants(validNodes, validEdges); !report.Valid() {
		t.Fatalf("valid graph violations = %+v", report.Violations)
	}

	unresolved := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "missing"}.ToNodeID()
	validEdges = append(validEdges, &basetypes.Edge{
		From: "a", To: unresolved, Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferredFallback,
		Meta: map[string]any{basetypes.MetaResolverReason: "unresolved_target"},
	})
	if report := ValidateGraphInvariants(validNodes, validEdges); !report.Valid() {
		t.Fatalf("valid unresolved graph violations = %+v", report.Violations)
	}

	invalid := []*basetypes.Edge{{From: "a", To: "missing", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTInferredFallback}}
	report := ValidateGraphInvariants(validNodes, invalid)
	if report.Valid() || !hasViolation(report, "missing_to_node") || !hasViolation(report, "low_confidence_missing_metadata") {
		t.Fatalf("invalid graph report = %+v", report)
	}
}

func TestValidateGraphInvariantsContext(t *testing.T) {
	graph := graph_memory.New()
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "a"})
	graph.AddNodeContext(context.Background(), &basetypes.Node{ID: "b"})
	graph.AddEdgeContext(context.Background(), &basetypes.Edge{
		From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved,
	})
	report, err := ValidateGraphInvariantsContext(context.Background(), graph)
	if err != nil {
		t.Fatalf("ValidateGraphInvariantsContext: %v", err)
	}
	if !report.Valid() {
		t.Fatalf("context graph violations = %+v", report.Violations)
	}
}

func chainHop(from, to string, origin string, reason string) ChainHop {
	return ChainHop{From: from, To: to, Kind: basetypes.EdgeCalls, Origin: origin, ResolverReason: reason}
}

func hasViolation(report GraphInvariantReport, code string) bool {
	for _, violation := range report.Violations {
		if violation.Code == code {
			return true
		}
	}
	return false
}
