package flowhttp

import (
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestSortFlowPaths(t *testing.T) {
	path := func(id string, confidence float64, edges int) flowPath {
		result := flowPath{SourceID: id, Confidence: confidence}
		for index := 0; index < edges; index++ {
			result.Edges = append(result.Edges, &graphview.Relation{From: id, To: id, Kind: "calls"})
		}
		return result
	}
	tests := []struct {
		name string
		mode string
		want []string
	}{
		{name: "confidence", mode: flowPathSortConfidence, want: []string{"high-short", "high-long", "low"}},
		{name: "shortest", mode: flowPathSortShortest, want: []string{"low", "high-short", "high-long"}},
		{name: "longest", mode: flowPathSortLongest, want: []string{"high-long", "high-short", "low"}},
		{name: "original", mode: flowPathSortOriginal, want: []string{"low", "high-long", "high-short"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			paths := []flowPath{path("low", 0.7, 1), path("high-long", 1, 3), path("high-short", 1, 2)}
			sortFlowPaths(paths, test.mode)
			for index, want := range test.want {
				if paths[index].SourceID != want {
					t.Fatalf("paths[%d] = %q, want %q", index, paths[index].SourceID, want)
				}
			}
		})
	}
}

func TestNormalizeFlowPathSort(t *testing.T) {
	if got, err := normalizeFlowPathSort(""); err != nil || got != flowPathSortConfidence {
		t.Fatalf("default sort = %q, %v", got, err)
	}
	if _, err := normalizeFlowPathSort("invalid"); err == nil {
		t.Fatal("invalid sort was accepted")
	}
}
