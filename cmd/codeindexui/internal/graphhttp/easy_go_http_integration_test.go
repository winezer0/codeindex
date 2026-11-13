package graphhttp

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/tsmgr"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/webtest/httpfixture"
)

// TestHTTPStatsShowsThirdPartyPackages verifies package classification with a real dependency-bearing fixture.
func TestHTTPStatsShowsThirdPartyPackages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real go-sec-code indexing and HTTP integration in short mode")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "vulndemo", "others", "go-sec-code"))
	if err != nil {
		t.Fatal(err)
	}
	databasePath := filepath.Join(t.TempDir(), "go-sec-code.sqlite")
	writer, err := graph_sqlite.Open(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	registry := tsmgr.NewRegistry()
	registry.RegisterAll()
	config := indexer.DefaultConfig()
	config.MaxWorkers = 1
	config.CrashIsolation = false
	config.EnableGoAnalysis = true
	config.EnableLSP = false
	config.EnableSCIP = false
	config.EnableSemanticPhase = false
	idx, err := indexer.New(writer, registry, config, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = idx.IndexCtx(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	provider, err := graph_sqlite.OpenReadOnlyValidated(databasePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = provider.Close() })

	response := httpfixture.Serve(webQueryHandler(t, provider), http.MethodGet, "/api/codegraph/stats", "")
	if response.Code != http.StatusOK {
		t.Fatalf("stats response = %d %s", response.Code, response.Body.String())
	}
	var stats scopedStatsResponse
	if err = json.Unmarshal(response.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if !stats.PackageStatsExact {
		t.Fatalf("package stats are truncated: %+v", stats.SupplementTruncation)
	}
	if stats.DependencyCallPackageCount < 1 {
		t.Fatalf("dependency_call_package_count = %d, want at least 1", stats.DependencyCallPackageCount)
	}
	if stats.InternalPackageCount+stats.StdlibCallPackageCount+stats.DependencyCallPackageCount != stats.PackageCount {
		t.Fatalf("package partition = internal %d + stdlib %d + dependency %d, total %d",
			stats.InternalPackageCount, stats.StdlibCallPackageCount, stats.DependencyCallPackageCount, stats.PackageCount)
	}
}
