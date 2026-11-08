package engine

import (
	"testing"

	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

func TestDedupFindings_SamePath(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "r1", RuleType: rule.ModeCF, Severity: rule.SeverityMedium,
			Subject: &toolscontract.NodeInfo{ID: "src1", Name: "src.A"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
		{RuleName: "r1", RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
			Subject: &toolscontract.NodeInfo{ID: "src1", Name: "src.A"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
	}
	result := dedupFindings(findings)
	if len(result) != 1 {
		t.Fatalf("expected 1 dedup finding (same rule+path), got %d", len(result))
	}
	if result[0].Severity != rule.SeverityHigh {
		t.Errorf("expected SeverityHigh, got %s", result[0].Severity)
	}
}

func TestDedupFindings_DifferentType(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "r1", RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
			Subject: &toolscontract.NodeInfo{ID: "src1", Name: "src.A"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
		{RuleName: "r2", RuleType: rule.ModeTF, Severity: rule.SeverityHigh,
			Subject: &toolscontract.NodeInfo{ID: "src1", Name: "src.A"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
	}
	result := dedupFindings(findings)
	if len(result) != 2 {
		t.Fatalf("expected 2 findings (different types), got %d", len(result))
	}
}

func TestDedupFindings_DifferentSource(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "r1", RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
			Subject: &toolscontract.NodeInfo{ID: "src1", Name: "src.A"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
		{RuleName: "r2", RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
			Subject: &toolscontract.NodeInfo{ID: "src2", Name: "src.C"}, Target: &toolscontract.NodeInfo{ID: "snk1", Name: "snk.B"}},
	}
	result := dedupFindings(findings)
	if len(result) != 2 {
		t.Fatalf("expected 2 findings (different sources), got %d", len(result))
	}
}

func TestDedupFindings_Empty(t *testing.T) {
	if result := dedupFindings(nil); result != nil {
		t.Errorf("nil should return nil")
	}
	if result := dedupFindings([]*types.Finding{}); len(result) != 0 {
		t.Errorf("empty slice should return empty")
	}
}

func TestDedupFindings_Single(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "r1", RuleType: rule.ModeCF, Severity: rule.SeverityLow},
	}
	result := dedupFindings(findings)
	if len(result) != 1 {
		t.Fatalf("expected 1, got %d", len(result))
	}
}

// TestDedupFindingsTextLocations verifies distinct text matches are preserved.
func TestDedupFindingsTextLocations(t *testing.T) {
	findings := []*types.Finding{
		{RuleName: "secret", RuleType: rule.ModeNone, FilePath: "main.go", StartLine: 10, EndLine: 10, PatternUsed: "secret"},
		{RuleName: "secret", RuleType: rule.ModeNone, FilePath: "main.go", StartLine: 20, EndLine: 20, PatternUsed: "secret"},
		{RuleName: "secret", RuleType: rule.ModeNone, FilePath: "main.go", StartLine: 10, EndLine: 10, PatternUsed: "secret"},
	}
	result := dedupFindings(findings)
	if len(result) != 2 {
		t.Fatalf("dedupFindings() = %d findings, want 2", len(result))
	}
	if result[0].StartLine != 10 || result[1].StartLine != 20 {
		t.Fatalf("dedupFindings() order = %d,%d", result[0].StartLine, result[1].StartLine)
	}
}

// TestDedupFindingsUsesNodeLocations verifies that different node locations remain distinct.
func TestDedupFindingsAvoidsDelimiterCollisions(t *testing.T) {
	findings := []*types.Finding{
		{
			RuleName: "path", RuleType: rule.ModeCF,
			Path: []types.PathHop{{
				From: &toolscontract.NodeInfo{FilePath: "a.go", StartLine: 1},
				To:   &toolscontract.NodeInfo{FilePath: "a.go", StartLine: 2},
			}},
		},
		{
			RuleName: "path", RuleType: rule.ModeCF,
			Path: []types.PathHop{{
				From: &toolscontract.NodeInfo{FilePath: "a.go", StartLine: 1},
				To:   &toolscontract.NodeInfo{FilePath: "a.go", StartLine: 3},
			}},
		},
	}
	if result := dedupFindings(findings); len(result) != 2 {
		t.Fatalf("dedupFindings() = %d findings", len(result))
	}
}

func TestDedupFindingsPreservesRootAndQueryShape(t *testing.T) {
	base := types.Finding{RuleName: "r", RuleType: rule.ModeCF, Subject: &toolscontract.NodeInfo{ID: "source"}, Target: &toolscontract.NodeInfo{ID: "sink"}}
	first, second, third := base, base, base
	first.RootID, first.QueryShape = "root-a", types.QueryShapePair
	second.RootID, second.QueryShape = "root-b", types.QueryShapePair
	third.RootID, third.QueryShape = "root-a", types.QueryShapeSourceOnly
	if got := dedupFindings([]*types.Finding{&first, &second, &third}); len(got) != 3 {
		t.Fatalf("dedupFindings() = %d, want distinct root/query contexts", len(got))
	}
}
