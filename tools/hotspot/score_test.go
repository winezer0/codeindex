package hotspot

import (
	"math"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestScore verifies raw inputs, exact additive explanations and external saturation.
func TestScore(t *testing.T) {
	for _, test := range []struct {
		name     string
		external int
		want     float64
	}{
		{"none", 0, 0}, {"one", 1, 1}, {"fractional", 2, math.Log2(3)},
		{"three", 3, 2}, {"cap boundary", 7, 3}, {"above cap", 1000, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			metric := Metrics{FanIn: 2, FanOut: 7 + test.external, ProjectFanOut: 3, UnknownFanOut: 4, ExternalFanOut: test.external}
			score, factors := Score(metric, true)
			want := []toolscontract.HotspotFactorDetail{
				{Name: "fan_in", Value: 2, Weight: 2, Contribution: 4},
				{Name: "project_fan_out", Value: 3, Weight: 1, Contribution: 3},
				{Name: "unknown_fan_out", Value: 4, Weight: 1, Contribution: 4},
				{Name: "external_fan_out", Value: float64(test.external), Weight: 1, Transform: "min(log2(1+value),3)", Contribution: test.want},
				{Name: "entrypoint_reachable", Value: 1, Weight: 5, Contribution: 5},
			}
			if math.Abs(score-(16+test.want)) > 1e-12 || !reflect.DeepEqual(factors, want) {
				t.Fatalf("got score=%v factors=%+v; want score=%v factors=%+v", score, factors, 16+test.want, want)
			}
		})
	}
	score, factors := Score(Metrics{}, false)
	if score != 0 || factors[4].Value != 0 || factors[4].Contribution != 0 {
		t.Fatalf("unreachable isolated score=%v factors=%+v", score, factors)
	}
}

// TestCallClassification keeps absent/generated metadata unknown and honors external evidence.
func TestCallClassification(t *testing.T) {
	for _, test := range []struct {
		name   string
		target *basetypes.Node
		edge   basetypes.Edge
		want   Metrics
	}{
		{name: "local", target: &basetypes.Node{ModuleClass: basetypes.ModuleLocalProject}, want: Metrics{FanOut: 1, ProjectFanOut: 1}},
		{name: "workspace", target: &basetypes.Node{ModuleClass: basetypes.ModuleWorkspace}, want: Metrics{FanOut: 1, ProjectFanOut: 1}},
		{name: "standard", target: &basetypes.Node{ModuleClass: basetypes.ModuleStandardLibrary}, want: Metrics{FanOut: 1, ExternalFanOut: 1}},
		{name: "dependency", target: &basetypes.Node{ModuleClass: basetypes.ModuleDependency}, want: Metrics{FanOut: 1, ExternalFanOut: 1}},
		{name: "system", target: &basetypes.Node{ModuleClass: basetypes.ModuleSystem}, want: Metrics{FanOut: 1, ExternalFanOut: 1}},
		{name: "generated", target: &basetypes.Node{ModuleClass: basetypes.ModuleGenerated}, want: Metrics{FanOut: 1, UnknownFanOut: 1}},
		{name: "missing", want: Metrics{FanOut: 1, UnknownFanOut: 1}},
		{name: "unknown", target: &basetypes.Node{}, want: Metrics{FanOut: 1, UnknownFanOut: 1}},
		{name: "edge local", edge: basetypes.Edge{TargetModuleClass: basetypes.ModuleLocalProject}, want: Metrics{FanOut: 1, ProjectFanOut: 1}},
		{name: "edge external", edge: basetypes.Edge{ResolutionState: basetypes.ResolutionExternal}, want: Metrics{FanOut: 1, ExternalFanOut: 1}},
		{name: "boundary overrides local", target: &basetypes.Node{ModuleClass: basetypes.ModuleLocalProject}, edge: basetypes.Edge{CallBoundaryKind: basetypes.CallBoundaryHTTP}, want: Metrics{FanOut: 1, ExternalFanOut: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var got Metrics
			got.addCall(&test.edge, test.target)
			if got != test.want {
				t.Fatalf("got %+v; want %+v", got, test.want)
			}
		})
	}
}
