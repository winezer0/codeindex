package pathmatch

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/ruleengine/rule"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestAcceptSupplemental reapplies traversal restrictions to detached discoveries.
func TestAcceptSupplemental(t *testing.T) {
	current := &rule.Rule{Mode: rule.ModeCF, MaxDepth: 1, EdgeFilters: &rule.EdgeFilters{Kinds: []string{string(basetypes.EdgeCalls)}, Origins: []string{basetypes.OriginASTResolved}}}
	nodes := map[string]*toolscontract.NodeInfo{"a": {ID: "a"}, "b": {ID: "b"}}
	base := toolscontract.GraphPath{NodeIDs: []string{"a", "b"}, Classification: toolscontract.FlowPathExecutionOnly, Edges: []toolscontract.EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved, ResolutionState: "resolved"}}}
	require.True(t, AcceptSupplemental(current, base, nodes, toolscontract.FlowQueryOptions{MaxDepth: MaxFlowDepth}))
	for _, test := range []struct {
		name   string
		change func(*toolscontract.GraphPath)
	}{
		{"truncated", func(p *toolscontract.GraphPath) { p.Truncated = true }},
		{"unverified", func(p *toolscontract.GraphPath) { p.Classification = "candidate" }},
		{"unresolved", func(p *toolscontract.GraphPath) { p.Edges[0].ResolutionState = "unresolved" }},
		{"origin", func(p *toolscontract.GraphPath) { p.Edges[0].Origin = "other" }},
		{"edge kind", func(p *toolscontract.GraphPath) { p.Edges[0].Kind = basetypes.EdgeArgOf }},
		{"disconnected", func(p *toolscontract.GraphPath) { p.Edges[0].To = "c" }},
		{"over depth", func(p *toolscontract.GraphPath) {
			p.NodeIDs = append(p.NodeIDs, "a")
			p.Edges = append(p.Edges, toolscontract.EdgeInfo{From: "b", To: "a", Kind: basetypes.EdgeCalls, Origin: basetypes.OriginASTResolved})
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := toolscontract.CloneGraphPath(base)
			test.change(&path)
			require.False(t, AcceptSupplemental(current, path, nodes, toolscontract.FlowQueryOptions{MaxDepth: MaxFlowDepth}))
		})
	}
	require.False(t, AcceptSupplemental(current, base, nil, toolscontract.FlowQueryOptions{MaxDepth: MaxFlowDepth}))
	current.Mode = rule.ModeTF
	require.False(t, AcceptSupplemental(current, base, nodes, toolscontract.FlowQueryOptions{MaxDepth: MaxFlowDepth}))
}

// TestSupplementalRuntimeDepth shares native rule override and runtime default semantics.
func TestSupplementalRuntimeDepth(t *testing.T) {
	current := &rule.Rule{Mode: rule.ModeCF}
	nodes := map[string]*toolscontract.NodeInfo{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}}
	path := toolscontract.GraphPath{NodeIDs: []string{"a", "b", "c"}, Classification: toolscontract.FlowPathExecutionOnly,
		Edges: []toolscontract.EdgeInfo{{From: "a", To: "b", Kind: basetypes.EdgeCalls}, {From: "b", To: "c", Kind: basetypes.EdgeCalls}}}
	require.False(t, AcceptSupplemental(current, path, nodes, toolscontract.FlowQueryOptions{MaxDepth: 1}))
	require.True(t, AcceptSupplemental(current, path, nodes, toolscontract.FlowQueryOptions{MaxDepth: 2}))
	current.MaxDepth = 2
	require.True(t, AcceptSupplemental(current, path, nodes, toolscontract.FlowQueryOptions{MaxDepth: 1}))
}
