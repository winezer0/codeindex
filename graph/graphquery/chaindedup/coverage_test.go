package chaindedup

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestConservativeCoverage checks branch coverage and evidence preservation together.
func TestConservativeCoverage(t *testing.T) {
	tests := []struct {
		name  string
		paths []Candidate
		want  []string
	}{
		{"long short and shortcut", []Candidate{
			{Nodes: []string{"a", "b", "c", "d"}, StableKey: "long"},
			{Nodes: []string{"b", "c"}, StableKey: "short"},
			{Nodes: []string{"a", "c", "d"}, StableKey: "shortcut"},
		}, []string{"long", "shortcut"}},
		{"different groups", []Candidate{
			{Nodes: []string{"a", "b"}, GroupKey: "one", StableKey: "one"},
			{Nodes: []string{"a", "b"}, GroupKey: "two", StableKey: "two"},
		}, []string{"one", "two"}},
		{"contained different groups", []Candidate{
			{Nodes: []string{"a", "b", "c"}, GroupKey: "one", StableKey: "long"},
			{Nodes: []string{"b", "c"}, GroupKey: "two", StableKey: "short"},
		}, []string{"long", "short"}},
		{"different edge kinds", []Candidate{
			{Nodes: []string{"a", "b", "c"}, Edges: []string{"calls", "calls"}, StableKey: "long"},
			{Nodes: []string{"b", "c"}, Edges: []string{"spawns"}, StableKey: "short"},
		}, []string{"long", "short"}},
		{"resolved short and potential long", []Candidate{
			{Nodes: []string{"a", "b", "c"}, State: "potential", StableKey: "long"},
			{Nodes: []string{"b", "c"}, State: "resolved", StableKey: "short"},
		}, []string{"long", "short"}},
		{"incomparable evidence", []Candidate{
			{Nodes: []string{"a", "b"}, State: "potential", Confidence: .9, StableKey: "candidate"},
			{Nodes: []string{"a", "b"}, State: "resolved", Confidence: .8, StableKey: "resolved"},
		}, []string{"candidate", "resolved"}},
		{"unknown state cannot replace resolved", []Candidate{
			{Nodes: []string{"a", "b", "c"}, Confidence: .9, StableKey: "long"},
			{Nodes: []string{"b", "c"}, State: "resolved", Confidence: .8, StableKey: "short"},
		}, []string{"long", "short"}},
		{"malformed edge sequence", []Candidate{
			{Nodes: []string{"a", "b", "c"}, Edges: []string{"calls"}, StableKey: "long"},
			{Nodes: []string{"b", "c"}, Edges: []string{"calls"}, StableKey: "short"},
		}, []string{"long", "short"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, reverse := range []bool{false, true} {
				paths := append([]Candidate(nil), tt.paths...)
				if reverse {
					for i, j := 0, len(paths)-1; i < j; i, j = i+1, j-1 {
						paths[i], paths[j] = paths[j], paths[i]
					}
				}
				indexes, err := retainIndexes(paths, policyCovered)
				if err != nil {
					t.Fatal(err)
				}
				got := make([]string, 0, len(indexes))
				for _, index := range indexes {
					got = append(got, paths[index].StableKey)
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Fatalf("retainIndexes() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// TestCoverageMalformedInputRetainsUncertainEvidence checks defensive retention boundaries.
func TestCoverageMalformedInputRetainsUncertainEvidence(t *testing.T) {
	tests := []struct {
		name string
		path Candidate
	}{
		{"empty nodes", Candidate{}},
		{"unknown node", Candidate{Nodes: []string{"a", "", "b"}}},
		{"repeated node", Candidate{Nodes: []string{"a", "a", "b"}}},
		{"missing relation identity", Candidate{Nodes: []string{"a", "b"}, Relations: []Relation{{}}}},
		{"missing edge", Candidate{Nodes: []string{"a", "b", "c"}, Relations: []Relation{{Identity: "calls"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := retainIndexes([]Candidate{tt.path, tt.path}, policyCovered)
			if err != nil || !reflect.DeepEqual(got, []int{0, 1}) {
				t.Fatalf("retainIndexes() = %v, %v", got, err)
			}
		})
	}
	if got, err := retainIndexes(nil, selectionPolicy("invalid")); err != ErrUnsupportedPolicy || got != nil {
		t.Fatalf("invalid policy = %v, %v", got, err)
	}
	for _, invalid := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		got, err := retainIndexes([]Candidate{
			{Nodes: []string{"a", "b"}, Confidence: invalid, StableKey: "invalid"},
			{Nodes: []string{"a", "b"}, Confidence: .8, StableKey: "valid"},
		}, policyCovered)
		if err != nil || !reflect.DeepEqual(got, []int{1}) {
			t.Fatalf("invalid confidence = %v, %v", got, err)
		}
	}
}

// BenchmarkCoverageBoundedPaths measures the configured 500-path display candidate bound.
func BenchmarkCoverageBoundedPaths(b *testing.B) {
	paths := make([]Candidate, 500)
	for i := range paths {
		paths[i] = Candidate{Nodes: []string{"root", fmt.Sprint(i), "sink"}, StableKey: fmt.Sprint(i)}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := retainIndexes(paths, policyCovered); err != nil {
			b.Fatal(err)
		}
	}
}

// TestCoverageComparesEveryRelation prevents equal path minima from hiding a weaker shared edge.
func TestCoverageComparesEveryRelation(t *testing.T) {
	tests := []struct {
		name          string
		longOrigin    string
		shortOrigin   string
		longIdentity  string
		shortIdentity string
		want          []int
	}{
		{"same evidence", basetypes.OriginASTResolved, basetypes.OriginASTResolved, "calls:arg1", "calls:arg1", []int{0}},
		{"stronger shared edge", basetypes.OriginLSPResolved, basetypes.OriginASTResolved, "calls:arg1", "calls:arg1", []int{0}},
		{"weaker shared edge", basetypes.OriginTextMatched, basetypes.OriginASTResolved, "calls:arg1", "calls:arg1", []int{0, 1}},
		{"different slot", basetypes.OriginASTResolved, basetypes.OriginASTResolved, "calls:arg1", "calls:arg2", []int{0, 1}},
		{"unknown provenance", "vendor-a", "vendor-b", "calls:arg1", "calls:arg1", []int{0, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			long := Candidate{Nodes: []string{"a", "b", "c"}, StableKey: "long", Relations: []Relation{
				{Identity: "calls", Origin: basetypes.OriginASTResolved},
				{Identity: tt.longIdentity, Origin: tt.longOrigin},
			}}
			short := Candidate{Nodes: []string{"b", "c"}, StableKey: "short", Relations: []Relation{{Identity: tt.shortIdentity, Origin: tt.shortOrigin}}}
			got, err := retainIndexes([]Candidate{long, short}, policyCovered)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("retainIndexes() = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}
