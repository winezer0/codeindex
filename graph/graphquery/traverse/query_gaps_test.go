package traverse

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryGapCollectionIdentity preserves every field used by the original deduplication contract.
func TestQueryGapCollectionIdentity(t *testing.T) {
	base := QueryGap{Code: basetypes.GapOpaqueValueFlow, Scope: analysiscontract.GapScopeRoot,
		From: "source", To: "target", BreakpointNodeID: "owner", PrefixNodeIDs: []string{"source", "owner"}, Kind: basetypes.EdgeArgOf,
		BoundaryEdge: &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeArgOf, Line: 2},
		Diagnostic:   &basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow, FilePath: "main.go", Symbol: "owner", NodeID: "operation", Line: 3, Column: 4},
	}
	for _, test := range []struct {
		name   string
		change func(*QueryGap)
		same   bool
	}{
		{name: "identical", same: true, change: func(*QueryGap) {}},
		{name: "filtered nature", change: func(g *QueryGap) { g.Nature = analysiscontract.DiagnosticFiltered }},
		{name: "budget nature", change: func(g *QueryGap) { g.Truncated = true }},
		{name: "code", change: func(g *QueryGap) { g.Code = basetypes.GapValueDefinitionMissing }},
		{name: "scope", change: func(g *QueryGap) { g.Scope = analysiscontract.GapScopeQuery }},
		{name: "source", change: func(g *QueryGap) { g.From = "other" }},
		{name: "target", change: func(g *QueryGap) { g.To = "other" }},
		{name: "breakpoint", change: func(g *QueryGap) { g.BreakpointNodeID = "other" }},
		{name: "prefix", change: func(g *QueryGap) { g.PrefixNodeIDs = []string{"source", "other"} }},
		{name: "edge occurrence", change: func(g *QueryGap) { edge := *g.BoundaryEdge; edge.Line++; g.BoundaryEdge = &edge }},
		{name: "edge absent", change: func(g *QueryGap) { g.BoundaryEdge = nil }},
		{name: "kind", change: func(g *QueryGap) { g.Kind = basetypes.EdgeReturnsTo }},
		{name: "diagnostic absent", change: func(g *QueryGap) { g.Diagnostic = nil }},
		{name: "diagnostic code", change: func(g *QueryGap) { d := *g.Diagnostic; d.Code = basetypes.GapValueDefinitionMissing; g.Diagnostic = &d }},
		{name: "diagnostic file", change: func(g *QueryGap) { d := *g.Diagnostic; d.FilePath = "other.go"; g.Diagnostic = &d }},
		{name: "diagnostic symbol", change: func(g *QueryGap) { d := *g.Diagnostic; d.Symbol = "other"; g.Diagnostic = &d }},
		{name: "diagnostic node", change: func(g *QueryGap) { d := *g.Diagnostic; d.NodeID = "other"; g.Diagnostic = &d }},
		{name: "diagnostic line", change: func(g *QueryGap) { d := *g.Diagnostic; d.Line++; g.Diagnostic = &d }},
		{name: "diagnostic column", change: func(g *QueryGap) { d := *g.Diagnostic; d.Column++; g.Diagnostic = &d }},
		{name: "first observation retained", same: true, change: func(g *QueryGap) {
			g.LowerBound = 2
			d := *g.Diagnostic
			d.Message = "later detail"
			g.Diagnostic = &d
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			other := base
			test.change(&other)
			collection := queryGapCollection{values: []QueryGap{base}}
			collection.add(other)
			collection.add(other)
			want := []QueryGap{base}
			if !test.same {
				want = append(want, other)
			}
			require.Equal(t, want, collection.values)
			require.Equal(t, want, appendQueryGap([]QueryGap{base}, other))
		})
	}
}

// TestQueryGapPrefixesRemainDistinct avoids concatenation and delimiter collisions in path identity.
func TestQueryGapPrefixesRemainDistinct(t *testing.T) {
	var collection queryGapCollection
	want := []QueryGap{
		{PrefixNodeIDs: []string{"ab", "c"}}, {PrefixNodeIDs: []string{"a", "bc"}},
		{PrefixNodeIDs: []string{"a\x00b", "c"}}, {PrefixNodeIDs: []string{"a", "b\x00c"}},
		{PrefixNodeIDs: nil}, {PrefixNodeIDs: []string{""}},
	}
	for _, gap := range want {
		collection.add(gap)
		collection.add(gap)
	}
	require.Equal(t, want, collection.values)
}

// TestQueryGapCollectionLargeInput retains the full original order under repeated diagnostic observations.
func TestQueryGapCollectionLargeInput(t *testing.T) {
	var collection queryGapCollection
	var want []QueryGap
	for index := range 10000 {
		gap := QueryGap{Code: basetypes.GapOpaqueValueFlow, Diagnostic: &basetypes.StageDiagnostic{NodeID: strconv.Itoa(index)}}
		want = append(want, gap)
		collection.add(gap)
		collection.add(gap)
	}
	require.Equal(t, want, collection.values)
}

// BenchmarkQueryGapCollection tracks diagnostic merge scaling without changing acceptance thresholds.
func BenchmarkQueryGapCollection(b *testing.B) {
	for _, size := range []int{1000, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			gaps := make([]QueryGap, size)
			for index := range gaps {
				gaps[index] = QueryGap{Diagnostic: &basetypes.StageDiagnostic{NodeID: strconv.Itoa(index)}}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				var collection queryGapCollection
				for _, gap := range gaps {
					collection.add(gap)
					collection.add(gap)
				}
			}
		})
	}
}
