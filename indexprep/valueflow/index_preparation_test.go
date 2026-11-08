package valueflow_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/indexprep"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestGenerateWithCandidatesRebuildsResolverAndContracts verifies the complete upgrade graph.
func TestGenerateWithCandidatesRebuildsResolverAndContracts(t *testing.T) {
	root := t.TempDir()
	writeUpgradeFixture(t, root)
	basePath := filepath.Join(root, "base.sqlite")
	upgradePath := filepath.Join(root, "upgrade.sqlite")

	if _, err := indexprep.Generate(context.Background(), fixtureIndexRequest(root, basePath, nil)); err != nil {
		t.Fatalf("base Generate() error = %v", err)
	}
	baseProvider := openProvider(t, basePath)
	driver := findCallable(t, baseProvider, "Driver")
	baseFlow := countValueFlow(t, baseProvider)
	t.Logf("base driver=%s flow=%d", driver.ID, baseFlow)
	logValueFlowEdges(t, baseProvider, "base")
	if hasValueFlowEdge(t, baseProvider, "input", "complex") {
		t.Fatal("base graph unexpectedly contains complex value flow")
	}
	baseMatches := countEdges(t, baseProvider, basetypes.EdgeMatches)
	if err := baseProvider.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := indexprep.Generate(context.Background(), fixtureIndexRequest(root, upgradePath, []enrichment.FullValueFlowCandidate{{
		FilePath: "main.go", FunctionID: driver.ID, Language: basetypes.LanguageGo,
	}})); err != nil {
		t.Fatalf("GenerateWithCandidates() error = %v", err)
	}
	upgradeProvider := openProvider(t, upgradePath)
	t.Cleanup(func() {
		if err := upgradeProvider.Close(); err != nil {
			t.Error(err)
		}
	})
	upgradeFlow := countValueFlow(t, upgradeProvider)
	t.Logf("upgrade flow=%d", upgradeFlow)
	logValueFlowEdges(t, upgradeProvider, "upgrade")
	if upgradeFlow <= baseFlow {
		t.Fatalf("candidate upgrade value_flow count = %d, base = %d", upgradeFlow, baseFlow)
	}
	if !hasValueFlowEdge(t, upgradeProvider, "input", "complex") {
		t.Fatal("candidate upgrade omitted complex value flow")
	}
	if got := countEdges(t, upgradeProvider, basetypes.EdgeMatches); got != baseMatches || got == 0 {
		t.Fatalf("contract matches after upgrade = %d, base = %d", got, baseMatches)
	}
	assertCallPath(t, upgradeProvider, "Handler", "Driver")
}

// writeUpgradeFixture copies the shared complete upgrade fixture from vulndemo.
func writeUpgradeFixture(t *testing.T, root string) {
	t.Helper()
	copyPreparationFixture(t, root, "go", "main.go", false)
}

// openProvider opens a generated SQLite graph provider.
func openProvider(t *testing.T, path string) *graph_sqlite.Store {
	t.Helper()
	provider, err := graph_sqlite.OpenReadOnlyValidated(path)
	if err != nil {
		t.Fatalf("sqlite.New() error = %v", err)
	}
	return provider
}

// findCallable finds one callable by exact text and returns its stable graph ID.
func findCallable(t *testing.T, provider *graph_sqlite.Store, name string) *basetypes.Node {
	t.Helper()
	nodes, err := provider.QueryNodesContext(context.Background(), graph_store.NodeQuery{Text: name, Limit: 50})
	if err != nil {
		t.Fatalf("QueryNodes(%q) error = %v", name, err)
	}
	for _, node := range nodes {
		if node != nil && (node.Name == name || strings.HasSuffix(node.QualName, "."+name)) {
			return node
		}
	}
	t.Fatalf("callable %q not found", name)
	return nil
}

// countValueFlow counts data-flow edges emitted from nodes matching a name.
func countValueFlow(t *testing.T, provider *graph_sqlite.Store) int {
	t.Helper()
	edges, err := provider.QueryEdgesContext(context.Background(), graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}})
	if err != nil {
		t.Fatalf("EdgesByKind(value_flow) error = %v", err)
	}
	return len(edges)
}

// logValueFlowEdges logs the compact edge identity while diagnosing fixture behavior.
func logValueFlowEdges(t *testing.T, provider *graph_sqlite.Store, label string) {
	t.Helper()
	edges, err := provider.QueryEdgesContext(context.Background(), graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}})
	if err != nil {
		t.Fatalf("EdgesByKind(value_flow) error = %v", err)
	}
	for _, edge := range edges {
		t.Logf("%s value_flow %s -> %s", label, edge.From, edge.To)
	}
}

// hasValueFlowEdge reports whether a value-flow edge connects the named nodes.
func hasValueFlowEdge(t *testing.T, provider *graph_sqlite.Store, fromName, toName string) bool {
	t.Helper()
	edges, err := provider.QueryEdgesContext(context.Background(), graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{basetypes.EdgeValueFlow}})
	if err != nil {
		t.Fatalf("EdgesByKind(value_flow) error = %v", err)
	}
	for _, edge := range edges {
		from := basetypes.ToNodeFromID(edge.From)
		to := basetypes.ToNodeFromID(edge.To)
		if from.Name == fromName && to.Name == toName {
			return true
		}
	}
	return false
}

// countEdges counts edges of one graph kind.
func countEdges(t *testing.T, provider *graph_sqlite.Store, kind basetypes.EdgeKind) int {
	t.Helper()
	edges, err := provider.QueryEdgesContext(context.Background(), graph_store.EdgeQuery{Kinds: []basetypes.EdgeKind{kind}})
	if err != nil {
		t.Fatalf("EdgesByKind(%q) error = %v", kind, err)
	}
	return len(edges)
}

// assertCallPath verifies resolver-produced call connectivity in the upgraded graph.
func assertCallPath(t *testing.T, provider *graph_sqlite.Store, fromName, toName string) {
	t.Helper()
	from := findCallable(t, provider, fromName)
	to := findCallable(t, provider, toName)
	queries := preparationQueries(t, provider, "")
	var result toolscontract.FlowPathResult
	err := queries.WithService(t.Context(), func(service *queryserv.Service) error {
		var queryErr error
		result, queryErr = service.QueryFlowPaths(t.Context(), toolscontract.FlowPathRequest{
			SourceIDs: []string{from.ID}, TargetIDs: []string{to.ID},
			FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowCall, EdgeKinds: []basetypes.EdgeKind{basetypes.EdgeCalls}, MaxDepth: 5},
		})
		return queryErr
	})
	paths := result.Paths
	if err != nil || len(paths) == 0 {
		t.Fatalf("FindPaths(%s,%s) = %d, %v", fromName, toName, len(paths), err)
	}
}
