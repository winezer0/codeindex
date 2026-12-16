package queryserv

import (
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/internal/testfixture"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestSourceOperationsValueProjections preserves container paths across the production query boundary.
func TestSourceOperationsValueProjections(t *testing.T) {
	root, err := testfixture.Path("others/ast-binding")
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewServiceWithRoot(graph_memory.New(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	for _, test := range []struct{ file, value, target string }{
		{"projections.py", "value", "box.field"},
		{"projections.js", "value", "box.field"},
		{"projections.ts", "value", "box.field"},
		{"Projections.cs", "value", "box.Field"},
		{"projections.php", "$value", "$box->field"},
		{"projections.rs", "value", "second"},
	} {
		t.Run(test.file, func(t *testing.T) {
			result, err := service.SourceOperations(t.Context(), toolscontract.SourceOperationsRequest{FilePath: test.file, AllowedPaths: []string{test.file}})
			if err != nil || len(result.Gaps) != 0 {
				t.Fatalf("gaps=%v error=%v", result.Gaps, err)
			}
			returned, received, written := false, false, test.target == "second"
			for _, operation := range result.Operations {
				for _, value := range operation.ProjectedReturns {
					if value.Expression.Text == test.value && value.ReturnPosition == 0 && slices.Equal(value.ValuePath, []int{1}) {
						returned = true
					}
				}
				for _, value := range operation.Results {
					if value.Target.Text == test.target && value.ReturnPosition == 0 && slices.Equal(value.ValuePath, []int{1}) {
						received = true
					}
				}
				for _, access := range operation.Accesses {
					if access.Expression.Text == test.target && access.Written {
						written = true
					}
				}
			}
			if !returned || !received || !written {
				t.Fatalf("returned=%v received=%v written=%v", returned, received, written)
			}
		})
	}
}
