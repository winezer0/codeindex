package valueflow_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestNativePreparationTestFilePolicy verifies the complete SQLite indexing contract.
func TestNativePreparationTestFilePolicy(t *testing.T) {
	root := t.TempDir()
	copyPreparationFixture(t, root, "include_tests", "keep.go", false)

	for _, test := range []struct {
		name             string
		includeTestFiles bool
		wantTestFile     bool
		withCandidates   bool
	}{
		{name: "excluded", includeTestFiles: false, wantTestFile: false},
		{name: "included", includeTestFiles: true, wantTestFile: true},
		{name: "full_value_flow", includeTestFiles: false, wantTestFile: false, withCandidates: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "codeindex.sqlite")
			request := fixtureIndexRequest(root, dbPath, nil)
			request.IndexConfig.ExcludeTests = !test.includeTestFiles
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if test.withCandidates {
				request.IndexConfig = indexer.ApplyFullValueFlowCandidates(request.IndexConfig, nil)
				if request.IndexConfig.ParserOptions.MaxFullValueFlowCandidates <= 0 {
					request.IndexConfig.ParserOptions.MaxFullValueFlowCandidates = enrichment.DefaultFullValueFlowBudget().MaxCandidates
				}
			}
			_, generateErr := indexprep.Generate(ctx, request)
			if generateErr != nil {
				t.Fatalf("generate index error = %v", generateErr)
			}

			provider, err := graph_sqlite.OpenReadOnlyValidated(dbPath)
			if err != nil {
				t.Fatalf("sqlite.New() error = %v", err)
			}
			t.Cleanup(func() {
				if err := provider.Close(); err != nil {
					t.Error(err)
				}
			})

			nodes, err := provider.QueryNodesContext(ctx, graph_store.NodeQuery{Limit: 10000})
			if err != nil {
				t.Fatalf("QueryNodes() error = %v", err)
			}
			var hasTestFile, hasImportNode bool
			for _, node := range nodes {
				if strings.HasSuffix(node.FilePath, "_test.go") {
					hasTestFile = true
				}
				if node.Name == "bytes" {
					hasImportNode = true
				}
			}
			if hasTestFile != test.wantTestFile {
				t.Fatalf("test file presence = %v, want %v", hasTestFile, test.wantTestFile)
			}
			if hasImportNode {
				t.Fatal("ordinary import node was persisted")
			}

			queries := preparationQueries(t, provider, root)
			var result toolscontract.ImportBindingResult
			err = queries.WithService(ctx, func(service *queryserv.Service) error {
				var queryErr error
				result, queryErr = service.QueryImportBindings(ctx, toolscontract.ImportBindingQuery{FilePath: "keep.go"})
				return queryErr
			})
			bindings := result.Bindings
			if err != nil {
				t.Fatalf("ListImportBindings() error = %v", err)
			}
			if len(bindings) == 0 || bindings[0].ImportPath != "bytes" {
				t.Fatalf("production bytes binding was not preserved: %#v", bindings)
			}
		})
	}
}
