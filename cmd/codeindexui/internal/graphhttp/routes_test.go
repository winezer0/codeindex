package graphhttp

import (
	"testing"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/graphview"
)

func TestAnnotateNodeMatchReportsMatchedFieldAndKind(t *testing.T) {
	tests := []struct {
		name      string
		node      graphview.Node
		query     string
		wantField string
		wantKind  string
	}{
		{name: "exact name", node: graphview.Node{Name: "exec", QualName: "os/exec.Command", FilePath: "exec.go"}, query: "exec", wantField: "name", wantKind: "exact"},
		{name: "qualified prefix", node: graphview.Node{Name: "Command", QualName: "os/exec.Command", FilePath: "exec.go"}, query: "os/exec", wantField: "qual_name", wantKind: "prefix"},
		{name: "file contains", node: graphview.Node{Name: "Command", QualName: "os/exec.Command", FilePath: "stdlib/os/exec.go"}, query: "exec.go", wantField: "file_path", wantKind: "contains"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			annotateNodeMatch(&test.node, test.query)
			if test.node.MatchedField != test.wantField || test.node.MatchKind != test.wantKind {
				t.Fatalf("match = %s/%s, want %s/%s", test.node.MatchedField, test.node.MatchKind, test.wantField, test.wantKind)
			}
		})
	}
}
