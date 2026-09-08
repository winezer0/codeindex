package callresolution

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

type reExportIndex map[string][]ReExportEntry

func (index reExportIndex) ReExportEntries(fileID, name string) []ReExportEntry {
	return index[fileID+"\x00"+name]
}

// TestResolveReExport verifies recursion, renaming, cycles, de-duplication, and ambiguity.
func TestResolveReExport(t *testing.T) {
	t.Parallel()
	a := &basetypes.Node{ID: "a"}
	b := &basetypes.Node{ID: "b"}
	tests := []struct {
		name  string
		file  string
		index reExportIndex
		want  string
	}{
		{name: "direct", file: "root", index: reExportIndex{"root\x00Run": {{Candidate: a}}}, want: "a"},
		{name: "renamed nested", file: "root", index: reExportIndex{"root\x00Run": {{TargetFileID: "next", TargetName: "Execute"}}, "next\x00Execute": {{Candidate: a}}}, want: "a"},
		{name: "cycle", file: "root", index: reExportIndex{"root\x00Run": {{TargetFileID: "next"}}, "next\x00Run": {{TargetFileID: "root"}}}},
		{name: "deduplicated", file: "root", index: reExportIndex{"root\x00Run": {{Candidate: a}, {Candidate: a}}}, want: "a"},
		{name: "ambiguous", file: "root", index: reExportIndex{"root\x00Run": {{Candidate: a}, {Candidate: b}}}},
		{name: "missing input", index: reExportIndex{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ResolveReExport(test.file, "Run", test.index)
			if got == nil && test.want == "" {
				return
			}
			if got == nil || got.ID != test.want {
				t.Fatalf("ResolveReExport() = %#v, want %q", got, test.want)
			}
		})
	}
}
