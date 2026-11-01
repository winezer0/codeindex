package importbinding

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

type exportTestIndex map[reExportState][]ReExportEntry

// ReExportEntries supplies deterministic declaration identities for shared traversal tests.
func (index exportTestIndex) ReExportEntries(file, name string) []ReExportEntry {
	return index[reExportState{file, name}]
}

// TestExportTraversalBoundaries checks renamed revisits, ambiguity, incomplete hops, and traversal bounds.
func TestExportTraversalBoundaries(t *testing.T) {
	first, second := &basetypes.Node{ID: "first"}, &basetypes.Node{ID: "second"}
	for _, test := range []struct {
		name    string
		entries exportTestIndex
		valid   bool
	}{
		{"renamed same file", exportTestIndex{{"root", "Run"}: {{TargetFileID: "root", TargetName: "Execute"}}, {"root", "Execute"}: {{Candidate: first}}}, true},
		{"deduplicated", exportTestIndex{{"root", "Run"}: {{Candidate: first}, {Candidate: first}}}, true},
		{"ambiguous", exportTestIndex{{"root", "Run"}: {{Candidate: first}, {Candidate: second}}}, false},
		{"unknown branch", exportTestIndex{{"root", "Run"}: {{Candidate: first}, {Unresolved: true}}}, false},
		{"unavailable branch", exportTestIndex{{"root", "Run"}: {{Candidate: first}, {TargetFileID: "missing"}}}, false},
		{"cycle", exportTestIndex{{"root", "Run"}: {{TargetFileID: "root"}}}, false},
		{"empty target", exportTestIndex{{"root", "Run"}: {{}}}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveReExport("root", "Run", test.entries)
			if test.valid {
				require.Equal(t, first, got)
			} else {
				require.Nil(t, got)
			}
		})
	}
	require.Nil(t, ResolveReExport("", "Run", exportTestIndex{}))
	require.Nil(t, ResolveReExport("root", "", exportTestIndex{}))
	require.Nil(t, ResolveReExport("root", "Run", nil))
	chain := exportTestIndex{}
	for index := 0; index <= maxReExportStates; index++ {
		chain[reExportState{fmt.Sprint(index), "Run"}] = []ReExportEntry{{TargetFileID: fmt.Sprint(index + 1)}}
	}
	require.Nil(t, ResolveReExport("0", "Run", chain))
	wide := exportTestIndex{{"root", "Run"}: make([]ReExportEntry, maxReExportStates+1)}
	for index := range wide[reExportState{"root", "Run"}] {
		wide[reExportState{"root", "Run"}][index].TargetFileID = fmt.Sprint(index)
	}
	require.Nil(t, ResolveReExport("root", "Run", wide))
}
