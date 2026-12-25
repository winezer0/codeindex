package toolscontract

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestEdgeCoverageIdentity checks which differences require separate flow evidence.
func TestEdgeCoverageIdentity(t *testing.T) {
	base := EdgeInfo{From: "a", To: "b", Kind: "calls", HasArgIndex: true, ArgIndex: 1}
	tests := []struct {
		name      string
		change    func(*EdgeInfo)
		different bool
	}{
		{"call location", func(e *EdgeInfo) { e.Line = 9; e.SourceCol = 3; e.CallSiteID = "other"; e.OccurrenceID = "other" }, false},
		{"provenance", func(e *EdgeInfo) { e.Origin = "ast_resolved"; e.ResolutionState = "potential" }, false},
		{"argument", func(e *EdgeInfo) { e.ArgIndex = 2 }, true},
		{"unknown argument", func(e *EdgeInfo) { e.HasArgIndex = false }, true},
		{"return", func(e *EdgeInfo) { e.HasReturnPosition = true; e.ReturnPosition = 1 }, true},
		{"zero return", func(e *EdgeInfo) { e.HasReturnPosition = true }, true},
		{"edge kind", func(e *EdgeInfo) { e.Kind = "spawns" }, true},
		{"direction", func(e *EdgeInfo) { e.TraversalDirection = FlowDirectionReverse }, true},
		{"framework slot", func(e *EdgeInfo) { e.HasFrameworkTargetSlot = true; e.FrameworkTargetSlot = 2 }, true},
		{"dynamic key", func(e *EdgeInfo) { e.DynamicKey = "handler" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			other := base
			tt.change(&other)
			if got := base.CoverageIdentity() != other.CoverageIdentity(); got != tt.different {
				t.Fatalf("CoverageIdentity() differs = %t, want %t", got, tt.different)
			}
		})
	}
}

// TestOccurrenceCoverageIdentitySeparatesSitesAndPreservesStrengthComparison checks query-only occurrence retention.
func TestOccurrenceCoverageIdentitySeparatesSitesAndPreservesStrengthComparison(t *testing.T) {
	first := EdgeInfo{Kind: basetypes.EdgeCalls, From: "a", To: "b", SourceFile: "main.go", Line: 10, SourceCol: 2}
	second := first
	second.Line = 11
	if first.CoverageIdentity() != second.CoverageIdentity() {
		t.Fatal("semantic coverage changed")
	}
	if first.OccurrenceCoverageIdentity() == second.OccurrenceCoverageIdentity() {
		t.Fatal("call occurrences collapsed")
	}
	second = first
	second.Origin = basetypes.OriginASTResolved
	second.ResolutionState = string(basetypes.QueryStateResolved)
	if first.OccurrenceCoverageIdentity() != second.OccurrenceCoverageIdentity() {
		t.Fatal("evidence strength entered occurrence identity")
	}
	first.Meta = map[string]any{"invalid": func() {}}
	if first.OccurrenceCoverageIdentity() != "" {
		t.Fatal("invalid metadata accepted")
	}
}
