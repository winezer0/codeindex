package valueflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexprep"
)

// TestNativeCandidateIndexRequest preserves native defaults, audit selection and explicit parser limits.
func TestNativeCandidateIndexRequest(t *testing.T) {
	for _, test := range []struct {
		name    string
		include bool
		budget  *enrichment.FullValueFlowBudget
	}{
		{name: "native defaults"},
		{name: "test files", include: true},
		{name: "zero limits", budget: &enrichment.FullValueFlowBudget{}},
		{name: "explicit limits", budget: &enrichment.FullValueFlowBudget{MaxCandidates: 2, MaxValueFlowEdges: 17, MaxFunctionComplexity: 3, MaxLoopDepth: 1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			producer := Producer{Root: "root", IncludeTestFiles: test.include}
			build := enrichment.BuildRequest{
				Candidates: []enrichment.FullValueFlowCandidate{
					{FilePath: "main.go", FunctionID: " target "},
					{FilePath: "main.go", FunctionID: "target"},
					{FilePath: "main.go"},
				}}
			if test.budget != nil {
				build.Budget = *test.budget
			}
			got := producer.IndexRequest(build, "output.sqlite")
			want := indexprep.DefaultRequest("root")
			want.OutputPath = "output.sqlite"
			want.IndexConfig.ExcludeTests = !test.include
			want.IndexConfig.EnableLSP, want.IndexConfig.EnableSCIP = false, false
			want.IndexConfig.FullValueFlowCandidates = []string{"target"}
			budget := enrichment.NormalizeFullValueFlowBudget(build.Budget)
			want.IndexConfig.ParserOptions.MaxFullValueFlowEdges = budget.MaxValueFlowEdges
			want.IndexConfig.ParserOptions.MaxFullValueFlowCandidates = budget.MaxCandidates
			want.IndexConfig.ParserOptions.MaxFullValueFlowComplexity = budget.MaxFunctionComplexity
			want.IndexConfig.ParserOptions.MaxFullValueFlowLoopDepth = budget.MaxLoopDepth
			if got.IndexConfig.BuildIdentityProvider == nil || reflect.TypeOf(got.IndexConfig.BuildIdentityProvider) != reflect.TypeOf(want.IndexConfig.BuildIdentityProvider) {
				t.Fatal("native build identity provider was lost")
			}
			got.IndexConfig.BuildIdentityProvider, want.IndexConfig.BuildIdentityProvider = nil, nil
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("request=%+v want=%+v", got, want)
			}
			build.Candidates[0].FunctionID = "changed"
			if !reflect.DeepEqual(got.IndexConfig.FullValueFlowCandidates, []string{"target"}) {
				t.Fatal("request retained caller-owned candidate data")
			}
		})
	}
}

// TestNativeCandidateOverlayFailureCleansTemporaryIndex covers rejected writer requests without publication.
func TestNativeCandidateOverlayFailureCleansTemporaryIndex(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, test := range []struct {
		name string
		ctx  context.Context
		want error
	}{
		{"nil context", nil, graph_store.ErrNilContext},
		{"canceled", canceled, context.Canceled},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			_, err := (Producer{Root: root}).Produce(test.ctx, enrichment.BuildRequest{})
			if !errors.Is(err, test.want) {
				t.Fatalf("error=%v want=%v", err, test.want)
			}
			entries, err := os.ReadDir(filepath.Clean(root))
			if err != nil || len(entries) != 0 {
				t.Fatalf("failed writer retained temporary files: %v, %v", entries, err)
			}
		})
	}
}
