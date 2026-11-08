package valueflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexprep"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNativeValueFlowLifecycle uses actual Go extraction, SQLite publication and public flow queries.
// This targeted acceptance remains required because mocks cannot prove native fact identity preservation.
func TestNativeValueFlowLifecycle(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "vulndemo", "others", "full-value-flow", "go", "flow.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "flow.go"), data, 0600); err != nil {
		t.Fatal(err)
	}
	request := indexprep.DefaultRequest(root)
	request.OutputPath = filepath.Join(t.TempDir(), "base.sqlite")
	request.IndexConfig.EnableLSP, request.IndexConfig.EnableSCIP = false, false
	generated, err := indexprep.Generate(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	base, err := graph_sqlite.OpenReadOnlyValidated(generated.Path)
	if err != nil {
		t.Fatal(err)
	}
	source, err := codequery.NewPublishSource(base)
	if err != nil {
		t.Fatal(err)
	}
	queries, err := codequery.NewSession(codequery.SessionConfig{Root: root, Source: source, Closer: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := queries.Close(); err != nil {
			t.Error(err)
		}
	})
	store, err := codequery.NewEnhancementStore(queries, source)
	if err != nil {
		t.Fatal(err)
	}
	coordinator, err := enrichment.NewCoordinator(store, Producer{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.CaptureEnhancement(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	owners := nativeLifecycleNodes(t, queries, []string{"field_same", "field_sameInput", "field_sameOut"})
	owner := owners["field_same"]
	if err := coordinator.UpgradeFullValueFlow(t.Context(), []enrichment.FullValueFlowCandidate{{FilePath: owner.FilePath, FunctionID: owner.ID, Language: owner.Language}}); err != nil {
		t.Fatal(err)
	}
	after, err := store.CaptureEnhancement(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if before.Identity == after.Identity || before.Revision != after.Revision || after.Facts == nil || len(after.Facts.Nodes) == 0 || len(after.Facts.Edges) == 0 {
		t.Fatalf("before=%+v after=%+v", before, after)
	}
	var result toolscontract.FlowPathResult
	err = queries.WithService(t.Context(), func(service *codequery.Service) error {
		var err error
		result, err = service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{SourceIDs: []string{owners["field_sameInput"].ID}, TargetIDs: []string{owners["field_sameOut"].ID}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowTaint, MaxDepth: 16, Limit: 8, MaxNodes: 256, ScanBudget: 512, MaxStates: 1024}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Paths) == 0 {
		t.Fatalf("native published value path missing: %+v", result)
	}
	statuses := coordinator.FullValueFlowUpgradeStatusSnapshot()
	if len(statuses) == 0 {
		t.Fatal("enhancement outcome omitted")
	}
}

// nativeLifecycleNodes resolves fixture symbols through the same public query owner as flows.
func nativeLifecycleNodes(t *testing.T, queries *codequery.Session, names []string) map[string]toolscontract.NodeInfo {
	t.Helper()
	nodes := make(map[string]toolscontract.NodeInfo)
	for _, name := range names {
		err := queries.WithService(t.Context(), func(service *codequery.Service) error {
			result, err := service.QueryNodes(t.Context(), toolscontract.NodeCatalogRequest{Text: name, CatalogPage: toolscontract.CatalogPage{Limit: 100}})
			if err != nil {
				return err
			}
			for _, node := range result.Nodes {
				if node.Name == name {
					nodes[name] = node
					return nil
				}
			}
			return toolscontract.ErrNodeNotFound
		})
		if err != nil {
			t.Fatalf("resolve %s: %v", name, err)
		}
	}
	return nodes
}
