package mcp

import "testing"

func TestAdvancedTools(t *testing.T) {
	svc := newTestService(t)
	tests := []struct {
		name string
		run  func() error
	}{
		{name: "rules", run: func() error {
			result, err := svc.ListAuditRules(ListAuditRulesRequest{})
			if err == nil && len(result.Rules) == 0 {
				t.Fatalf("rules empty")
			}
			return err
		}},
		{name: "hotspots", run: func() error {
			result, err := svc.RiskHotspots(RiskHotspotsRequest{})
			if err == nil && result.Formula == "" {
				t.Fatalf("formula empty")
			}
			return err
		}},
		{name: "impact budget", run: func() error {
			result, err := svc.DependencyImpact(DependencyImpactRequest{Target: "std::os/exec::Command", ScanBudget: 1})
			if err == nil && !result.Truncated {
				t.Fatalf("expected truncation")
			}
			return err
		}},
		{name: "edge explanation", run: func() error {
			result, err := svc.ExplainNodeEdges(ExplainNodeEdgesRequest{ID: "main.go::Handle"})
			if err == nil && len(result.Edges) == 0 {
				t.Fatalf("explanations empty")
			}
			return err
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); err != nil {
				t.Fatalf("tool: %v", err)
			}
		})
	}
}
