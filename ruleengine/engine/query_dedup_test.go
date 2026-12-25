package engine

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	types "github.com/winezer0/codeindex/ruleengine/finding"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

func TestRetainPaths(t *testing.T) {
	tests := []struct {
		name       string
		policy     chaindedup.QueryScheme
		findings   []*types.Finding
		wantLabels []string
	}{
		{
			name:       "all retains every path",
			policy:     chaindedup.QuerySemantic,
			findings:   equivalentPaths(),
			wantLabels: []string{"short", "weak", "strong"},
		},
		{
			name:   "pathless findings remain distinct",
			policy: chaindedup.QuerySemantic,
			findings: []*types.Finding{
				{RuleName: "regex", RuleType: rule.ModeNone, Message: "first", FilePath: "a.go", StartLine: 1},
				{RuleName: "regex", RuleType: rule.ModeNone, Message: "second", FilePath: "a.go", StartLine: 2},
			},
			wantLabels: []string{"first", "second"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := mustDeduplicatePaths(test.findings, test.policy)
			if len(result) != len(test.wantLabels) {
				t.Fatalf("mustDeduplicatePaths() length = %d, want %d", len(result), len(test.wantLabels))
			}
			if test.policy == chaindedup.QuerySemantic {
				got := make(map[string]bool, len(result))
				for _, finding := range result {
					got[finding.Message] = true
				}
				for _, want := range test.wantLabels {
					if !got[want] {
						t.Fatalf("mustDeduplicatePaths() missing %q in %#v", want, got)
					}
				}
				return
			}
			for index, want := range test.wantLabels {
				if result[index].Message != want {
					t.Fatalf("mustDeduplicatePaths()[%d].Message = %q, want %q", index, result[index].Message, want)
				}
			}
		})
	}
}

func TestQueryDedupValidation(t *testing.T) {
	if New(Resources{}, nil).config.QueryDedup != chaindedup.QueryBalanced {
		t.Fatalf("default retention = %q", DefaultEngineConfig().QueryDedup)
	}
	for _, value := range []chaindedup.QueryScheme{"unknown", "highest_confidence", "node_edge_dedup"} {
		config := NewEngineConfig()
		config.QueryDedup = value
		engine := New(Resources{}, &rule.RuleSet{}, config)
		require.Error(t, engine.ValidateModes())
	}
}

// TestEngineDefaultPathCoverage verifies default convergence and explicit policy overrides.
func TestEngineDefaultPathCoverage(t *testing.T) {
	long := nodeSequenceFinding("rule", 0.9, "long", "a", "b", "c", "d")
	short := nodeSequenceFinding("rule", 0.9, "contained", "b", "c")
	branch := nodeSequenceFinding("rule", 0.9, "branch", "a", "c", "d")
	all := NewEngineConfig()
	all.QueryDedup = chaindedup.QuerySemantic
	for _, tt := range []struct {
		name    string
		configs []EngineConfig
		want    []string
	}{
		{"constructor default", nil, []string{"long", "branch"}},
		{"default config", []EngineConfig{DefaultEngineConfig()}, []string{"long", "branch"}},
		{"new config", []EngineConfig{NewEngineConfig()}, []string{"long", "branch"}},
		{"explicit all", []EngineConfig{all}, []string{"long", "contained", "branch"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			engine := New(Resources{}, &rule.RuleSet{}, tt.configs...)
			result := engine.mustSelectFindings([]*types.Finding{short, branch, long})
			var got []string
			for _, finding := range result {
				got = append(got, finding.Message)
			}
			require.ElementsMatch(t, tt.want, got)
		})
	}
}

func TestRetainPathsAllDeduplicatesEquivalentNodePathsDeterministically(t *testing.T) {
	resolved := equivalentNodePathFinding("resolved", 0.9, "calls", "resolved")
	potential := equivalentNodePathFinding("potential", 0.9, "calls", "potential")
	for _, findings := range [][]*types.Finding{{potential, resolved}, {resolved, potential}} {
		result := mustDeduplicatePaths(findings, chaindedup.QuerySemantic)
		if len(result) != 1 {
			t.Fatalf("mustDeduplicatePaths() = %d findings, want 1", len(result))
		}
		if result[0].Message != "resolved" {
			t.Fatalf("representative = %q, want resolved", result[0].Message)
		}
	}
}

func TestRetainPathsConservativePreservesDifferentRules(t *testing.T) {
	first := nodeSequenceFinding("rule-a", 0.8, "first", "source", "sink")
	second := nodeSequenceFinding("rule-b", 0.9, "second", "source", "sink")
	result := mustDeduplicatePaths([]*types.Finding{first, second}, chaindedup.QueryCovered)
	if len(result) != 2 {
		t.Fatalf("result = %#v, want both rule associations", result)
	}
}

func TestRetainPathsConservativeRemovesWeakerContainedShortPath(t *testing.T) {
	short := nodeSequenceFinding("same-rule", 0.8, "short", "source", "middle")
	long := nodeSequenceFinding("same-rule", 0.8, "long", "source", "middle", "sink")
	result := mustDeduplicatePaths([]*types.Finding{short, long}, chaindedup.QueryCovered)
	if len(result) != 1 || result[0].Message != "long" {
		t.Fatalf("result = %#v, want only long path", result)
	}
}

func TestRetainPathsConservativeKeepsHigherConfidenceShortPath(t *testing.T) {
	short := nodeSequenceFinding("same-rule", 0.9, "short", "source", "middle")
	long := nodeSequenceFinding("same-rule", 0.8, "long", "source", "middle", "sink")
	result := mustDeduplicatePaths([]*types.Finding{short, long}, chaindedup.QueryCovered)
	if len(result) != 2 {
		t.Fatalf("result length = %d, want both paths", len(result))
	}
}

func TestRetainPathsConservativeRequiresContiguousContainment(t *testing.T) {
	short := nodeSequenceFinding("same-rule", 0.8, "short", "source", "sink")
	long := nodeSequenceFinding("same-rule", 0.9, "long", "source", "middle", "other", "sink")
	result := mustDeduplicatePaths([]*types.Finding{short, long}, chaindedup.QueryCovered)
	if len(result) != 2 {
		t.Fatalf("result length = %d, want both paths", len(result))
	}
}

// TestRetainPathsSemanticPreservesRelationKinds checks representative selection inside one rule.
func TestRetainPathsSemanticPreservesRelationKinds(t *testing.T) {
	weak := nodeSequenceFindingWithEdgeKind("rule-a", 0.7, "weak", "calls", "source", "sink")
	strong := nodeSequenceFindingWithEdgeKind("rule-a", 0.9, "strong", "calls", "source", "sink")
	differentEdge := nodeSequenceFindingWithEdgeKind("rule-a", 0.99, "different-edge", "spawns", "source", "sink")
	result := mustDeduplicatePaths([]*types.Finding{weak, strong, differentEdge}, chaindedup.QuerySemantic)
	if len(result) != 2 {
		t.Fatalf("result length = %d, want 2", len(result))
	}
	seen := make(map[string]bool, len(result))
	for _, finding := range result {
		seen[finding.Message] = true
	}
	if !seen["strong"] || !seen["different-edge"] || seen["weak"] {
		t.Fatalf("result messages = %v, want strong and different-edge", seen)
	}
}

func TestQueryDedupValidationRejectsShortest(t *testing.T) {
	if chaindedup.QueryScheme("shortest").Valid() {
		t.Fatal("shortest policy must be removed")
	}
	if !chaindedup.QueryCovered.Valid() {
		t.Fatal("covered preset must be supported")
	}
}

func equivalentPaths() []*types.Finding {
	return []*types.Finding{
		pathFinding("weak", 0.7, basetypes.OriginASTResolved, 2, "w"),
		pathFinding("strong", 0.95, basetypes.OriginTextMatched, 3, "s"),
		pathFinding("short", 0.8, basetypes.OriginASTResolved, 1, "h"),
	}
}

func pathFinding(label string, confidence float64, origin string, hops int, pathID string) *types.Finding {
	path := make([]types.PathHop, hops)
	for index := range path {
		path[index] = types.PathHop{
			From: &toolscontract.NodeInfo{ID: "source"},
			Edge: &toolscontract.EdgeInfo{Kind: basetypes.EdgeKind(pathID), Origin: origin},
			To:   &toolscontract.NodeInfo{ID: "target"},
		}
	}
	return &types.Finding{
		RuleName:   "rule",
		RuleType:   rule.ModeCF,
		Message:    label,
		Confidence: confidence,
		Subject:    &toolscontract.NodeInfo{ID: "source"},
		Target:     &toolscontract.NodeInfo{ID: "target"},
		Path:       path,
	}
}

func equivalentNodePathFinding(message string, confidence float64, edgeKind string, state string) *types.Finding {
	from := &toolscontract.NodeInfo{ID: "source", FilePath: "main.go", StartLine: 10, StartCol: 2, QualName: "main.source"}
	to := &toolscontract.NodeInfo{ID: "sink", FilePath: "main.go", StartLine: 20, StartCol: 4, QualName: "main.sink"}
	return &types.Finding{
		RuleName: "rule", RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
		Message: message, Confidence: confidence, ResolutionState: basetypes.QueryResolutionState(state),
		Subject: from, Target: to,
		Path: []types.PathHop{{From: from, Edge: &toolscontract.EdgeInfo{From: from.ID, To: to.ID, Kind: basetypes.EdgeKind(edgeKind), ResolutionState: state}, To: to}},
	}
}

func nodeSequenceFinding(ruleName string, confidence float64, message string, names ...string) *types.Finding {
	return nodeSequenceFindingWithEdgeKind(ruleName, confidence, message, "calls", names...)
}

func nodeSequenceFindingWithEdgeKind(ruleName string, confidence float64, message, edgeKind string, names ...string) *types.Finding {
	nodes := make([]*toolscontract.NodeInfo, len(names))
	for index, name := range names {
		line := map[string]int{"source": 1, "middle": 2, "other": 3, "sink": 4}[name]
		if line == 0 {
			line = len(name) + 10
		}
		nodes[index] = &toolscontract.NodeInfo{
			ID: name, FilePath: "main.go", StartLine: line, StartCol: 1, QualName: "main." + name,
		}
	}
	path := make([]types.PathHop, 0, len(nodes)-1)
	for index := 0; index+1 < len(nodes); index++ {
		path = append(path, types.PathHop{
			From: nodes[index], Edge: &toolscontract.EdgeInfo{From: nodes[index].ID, To: nodes[index+1].ID, Kind: basetypes.EdgeKind(edgeKind)}, To: nodes[index+1],
		})
	}
	return &types.Finding{
		RuleID: ruleName, RuleName: ruleName, RuleType: rule.ModeCF, Severity: rule.SeverityHigh,
		Message: message, Confidence: confidence, Subject: nodes[0], Target: nodes[len(nodes)-1], Path: path,
	}
}

// TestExactRetentionKeepsOccurrencesAndIncompleteEvidence checks the production selector before mapping.
func TestExactRetentionKeepsOccurrencesAndIncompleteEvidence(t *testing.T) {
	makeFinding := func(line int) *types.Finding {
		f := nodeSequenceFinding("rule", 1, "occurrence", "source", "sink")
		f.Path[0].Edge.SourceFile = "main.go"
		f.Path[0].Edge.Line, f.Path[0].Edge.SourceCol = line, 2
		return f
	}
	first, same, other := makeFinding(10), makeFinding(10), makeFinding(11)
	config := NewEngineConfig()
	config.QueryDedup = chaindedup.QueryExact
	scanner := New(Resources{}, nil, config)
	require.ElementsMatch(t, []*types.Finding{first, other}, scanner.mustSelectFindings([]*types.Finding{first, same, other}))
	gap := makeFinding(10)
	gap.GraphGaps = []toolscontract.Gap{{Code: "incomplete"}}
	unknown := makeFinding(10)
	unknown.Path[0].Edge.SourceCol = 0
	otherRule := makeFinding(10)
	otherRule.RuleID = "other-rule"
	require.ElementsMatch(t, []*types.Finding{first, other, gap, unknown, otherRule},
		scanner.mustSelectFindings([]*types.Finding{first, other, gap, unknown, otherRule}))
	malformed := makeFinding(10)
	malformed.Path[0].To = nil
	require.Empty(t, findingChain(malformed).Nodes)
	require.Empty(t, findingChain(&types.Finding{}).Nodes)
	invalid := makeFinding(10)
	invalid.Path[0].Edge.To = "different"
	require.Empty(t, findingChain(invalid).Nodes)
	misaligned := nodeSequenceFinding("rule", 1, "misaligned", "source", "middle", "sink")
	for _, hop := range misaligned.Path {
		hop.Edge.SourceFile, hop.Edge.Line, hop.Edge.SourceCol = "main.go", 10, 2
	}
	misaligned.Path[1].From = &toolscontract.NodeInfo{ID: "unexpected"}
	require.Empty(t, findingChain(misaligned).Nodes)
	require.True(t, chaindedup.QueryExact.Valid())
	direct := &types.Finding{RuleID: "text", FilePath: "main.go", StartLine: 1}
	require.Equal(t, []*types.Finding{direct}, scanner.mustSelectFindings([]*types.Finding{nil, direct, direct}))
}
