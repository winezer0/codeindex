package queryserv

import (
	"encoding/json"
	"maps"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/ruleengine/resultdedup"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// asyncCoverageFixture supplies both legacy launch evidence and an exact authoritative invocation.
func asyncCoverageFixture() ([]*basetypes.Node, []*basetypes.Edge, toolscontract.GraphPath, toolscontract.GraphPath) {
	p, a, b := chainDefinition("prefix", 1, 10), chainDefinition("caller", 12, 20), chainDefinition("target", 30, 40)
	span := basetypes.SyntaxFact{Type: "call_expression", StartByte: 150, EndByte: 165, StartLine: 15, StartCol: 3, EndLine: 15, EndCol: 18}
	meta, _ := basetypes.CallSourceSpanMetadata(span)
	call := &basetypes.Edge{From: a.ID, To: b.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 15, SourceCol: 3, Origin: basetypes.OriginASTResolved, ResolutionState: basetypes.ResolutionResolved, Meta: map[string]any{basetypes.MetaReturnUsage: basetypes.ReturnUsageGoroutine, basetypes.MetaCallSourceSpan: meta, basetypes.MetaScopeID: a.ScopeID}}
	basetypes.EnsureCallSiteIdentity(call)
	spawn := &basetypes.Edge{From: a.ID, To: b.ID, Kind: basetypes.EdgeSpawns, SourceFile: "main.go", Line: 15, SourceCol: 3, Origin: basetypes.OriginASTInferred, Meta: map[string]any{basetypes.MetaMode: basetypes.MetaModeGoroutine}}
	first := &basetypes.Edge{From: p.ID, To: a.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 2, Origin: basetypes.OriginASTResolved}
	return []*basetypes.Node{p, a, b}, []*basetypes.Edge{first, call, spawn}, toolscontract.GraphPath{NodeIDs: []string{a.ID, b.ID}, Edges: []toolscontract.EdgeInfo{edgeInfo(spawn)}}, toolscontract.GraphPath{NodeIDs: []string{p.ID, a.ID, b.ID}, Edges: []toolscontract.EdgeInfo{edgeInfo(first), edgeInfo(call)}}
}

// TestAsyncOccurrenceCoverage requires source identity proof before replacing a comparison relation.
func TestAsyncOccurrenceCoverage(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		for _, test := range []struct {
			name   string
			change func([]*basetypes.Edge, *toolscontract.GraphPath)
			extra  bool
			want   bool
		}{
			{"legacy-occurrence", func([]*basetypes.Edge, *toolscontract.GraphPath) {}, false, true},
			{"different-position", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) { p.Edges[0].SourceCol++ }, false, false},
			{"missing-position", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) { p.Edges[0].SourceCol = 0 }, false, false},
			{"unknown-metadata", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) {
				p.Edges[0].Meta = maps.Clone(p.Edges[0].Meta)
				p.Edges[0].Meta["unknown_condition"] = "distinct"
			}, false, false},
			{"conflicting-identity", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) { p.Edges[0].OccurrenceID = "other-occurrence" }, false, false},
			{"conflicting-callsite", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) { p.Edges[0].CallSiteID = "other-site" }, false, false},
			{"reverse-evidence", func(_ []*basetypes.Edge, p *toolscontract.GraphPath) {
				p.Edges[0].TraversalDirection = toolscontract.FlowDirectionReverse
			}, false, false},
			{"missing-authoritative-span", func(e []*basetypes.Edge, _ *toolscontract.GraphPath) { delete(e[1].Meta, basetypes.MetaCallSourceSpan) }, false, false},
			{"span-outside-owner", func(e []*basetypes.Edge, _ *toolscontract.GraphPath) {
				span, _ := basetypes.CallSourceSpanFromMeta(e[1].Meta)
				span.EndLine = 25
				e[1].Meta[basetypes.MetaCallSourceSpan], _ = basetypes.CallSourceSpanMetadata(span)
			}, false, false},
			{"speculative-canonical", func(e []*basetypes.Edge, _ *toolscontract.GraphPath) { e[1].Origin = basetypes.OriginSpeculative }, false, false},
			{"callback-context", func(e []*basetypes.Edge, _ *toolscontract.GraphPath) {
				e[1].Meta[basetypes.MetaQueryCallbackContext] = true
			}, false, false},
			{"synchronous", func(e []*basetypes.Edge, _ *toolscontract.GraphPath) {
				e[1].Meta[basetypes.MetaReturnUsage] = basetypes.ReturnUsageDiscarded
			}, false, false},
			{"ambiguous-occurrence", func([]*basetypes.Edge, *toolscontract.GraphPath) {}, true, false},
		} {
			t.Run(backend+"/"+test.name, func(t *testing.T) {
				nodes, edges, short, _ := asyncCoverageFixture()
				test.change(edges, &short)
				if test.extra {
					other := *edges[1]
					other.Meta = maps.Clone(other.Meta)
					span, _ := basetypes.CallSourceSpanFromMeta(other.Meta)
					span.EndByte++
					span.EndCol++
					other.Meta[basetypes.MetaCallSourceSpan], _ = basetypes.CallSourceSpanMetadata(span)
					delete(other.Meta, basetypes.MetaOccurrenceID)
					basetypes.EnsureCallSiteIdentity(&other)
					edges = append(edges, &other)
				}
				s := dispatchService(t, backend == "sqlite", nodes, edges...)
				before, err := json.Marshal(short)
				require.NoError(t, err)
				withoutProof, err := s.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: short})
				require.NoError(t, err)
				require.Empty(t, withoutProof.CoverageRelations)
				got, err := s.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: short, IncludeCoverage: true})
				require.NoError(t, err)
				require.Len(t, got.CoverageRelations, 1)
				canonical := edgeInfo(edges[1]).OccurrenceCoverageIdentity()
				require.Equal(t, test.want, got.CoverageRelations[0].Identity == canonical)
				require.Equal(t, short.Edges[0].Origin, got.CoverageRelations[0].Origin)
				after, err := json.Marshal(short)
				require.NoError(t, err)
				require.Equal(t, string(before), string(after))
			})
		}
	}
}

// TestAsyncLongPathCoversLegacySuffix retains all original IDs and refuses to cover stronger evidence.
func TestAsyncLongPathCoversLegacySuffix(t *testing.T) {
	for _, sqlite := range []bool{false, true} {
		nodes, edges, short, long := asyncCoverageFixture()
		s := dispatchService(t, sqlite, nodes, edges...)
		inputs := make([]resultdedup.Candidate, 2)
		for i, path := range []toolscontract.GraphPath{long, short} {
			facts, err := s.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path, IncludeCoverage: true})
			require.NoError(t, err)
			inputs[i] = resultdedup.Candidate{Category: "same-risk", Chain: chaindedup.Candidate{Chain: facts.Chain, Nodes: path.NodeIDs, Relations: facts.CoverageRelations, Confidence: .5, State: "resolved", StableKey: []string{"a", "b"}[i]}, Matches: []resultdedup.Match{{RuleID: "rule", RecordID: []string{"long", "short"}[i]}}}
		}
		got, err := resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeBalanced})
		require.NoError(t, err)
		require.Len(t, got, 1)
		require.Equal(t, 0, got[0].Index)
		require.Equal(t, []resultdedup.Match{{RuleID: "rule", RecordID: "long"}, {RuleID: "rule", RecordID: "short"}}, got[0].Matches)
		inputs[1].Chain.Confidence = .9
		got, err = resultdedup.DeduplicateRuleResults(inputs, resultdedup.Options{Scheme: resultdedup.SchemeBalanced})
		require.NoError(t, err)
		require.Len(t, got, 2)
	}
}
