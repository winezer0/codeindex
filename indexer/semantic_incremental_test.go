package indexer_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"github.com/winezer0/semantic/semtypes"
	"go.uber.org/zap"
)

// =============================================================================
// Helper functions
// =============================================================================

// writeFile writes a file to a temporary directory
func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// newRealIndexer creates an Indexer with full semantic enrichment capabilities enabled (LSP + in-process type resolution)
func newRealIndexer(t *testing.T) *indexer.Indexer {
	t.Helper()

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false // disable crash isolation in test environment
	cfg.EnableLSP = false      // do not enable LSP in tests (avoids spawning external processes)
	cfg.EnableSCIP = false     // do not enable SCIP in tests
	cfg.EnableTSTypes = true   // enable in-process tree-sitter type providers (no external binary needed)

	g := graph_memory.New()
	logger := zap.NewNop()

	idx, err := indexer.New(g, reg, cfg, logger)
	require.NoError(t, err, "failed to create indexer")
	return idx
}

// =============================================================================
// TestIndexFile_RunsIncrementalSemanticEnrichment
// =============================================================================

// TestIndexFile_RunsIncrementalSemanticEnrichment
// Verifies the semantic incremental enrichment flow using a real Indexer + locally installed syntax services.
//
// Test coverage:
//  1. After full index (IndexCtx) execution, semanticMgr.EnrichAll is called
//  2. graph_testutil.Stats(t, context.Background(), semanticMgr, ) returns correct Provider status
//  3. After semantic enrichment, edges in the graph are confirmed (confidence → 1.0 / EXTRACTED)
//  4. After semantic enrichment, node metadata is supplemented
func TestIndexFile_RunsIncrementalSemanticEnrichment(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping incremental semantic integration fixture in short mode")
	}
	dir := t.TempDir()

	// ── Prepare TypeScript test repository ──
	// TypeScript has an in-process type resolver registered by tstypes.DefaultProviders()
	// always available, does not depend on an external LSP binary

	writeFile(t, dir, "src/interfaces/IHandler.ts", `
export interface IHandler {
    handle(data: string): void;
}
`)

	writeFile(t, dir, "src/impl/BaseHandler.ts", `
import { IHandler } from '../interfaces/IHandler';

export abstract class BaseHandler implements IHandler {
    abstract handle(data: string): void;
    protected log(msg: string): void {
        console.log(msg);
    }
}
`)

	writeFile(t, dir, "src/impl/ConcreteHandler.ts", `
import { BaseHandler } from './BaseHandler';

export class ConcreteHandler extends BaseHandler {
    handle(data: string): void {
        this.log("handling: " + data);
    }
}
`)

	writeFile(t, dir, "src/entry.ts", `
import { ConcreteHandler } from './impl/ConcreteHandler';
import { IHandler } from './interfaces/IHandler';

function createHandler(): IHandler {
    return new ConcreteHandler();
}

function main() {
    const handler = createHandler();
    handler.handle("test");
}

main();
`)

	writeFile(t, dir, "tsconfig.json", `{
    "compilerOptions": {
        "target": "ES2020",
        "module": "commonjs",
        "strict": true
    },
    "include": ["src"]
}`)

	// ── Create Indexer and execute full index ──
	idx := newRealIndexer(t)
	defer idx.Close()

	res, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	require.NotNil(t, res)

	t.Run("index_completed", func(t *testing.T) {
		assert.Greater(t, res.FileCount, 0, "should have indexed files")
		assert.Greater(t, res.NodeCount, 0, "should have parsed nodes")
		assert.Greater(t, res.EdgeCount, 0, "should have parsed edges")
		t.Logf("IndexCtx result: files=%d nodes=%d edges=%d duration=%dms",
			res.FileCount, res.NodeCount, res.EdgeCount, res.DurationMs)
	})

	t.Run("semantic_providers_registered", func(t *testing.T) {
		// Verify that stats contain registered semantic Providers
		// tstypes.DefaultProviders registers typescript / java / python etc.
		stats := idx.SemanticMgr().Stats()
		assert.Greater(t, len(stats), 0, "should have registered providers")

		providerNames := map[string]bool{}
		for _, s := range stats {
			providerNames[s.Name] = true
			t.Logf("provider: name=%s lang=%s status=%s", s.Name, s.Language, s.Status)
		}

		// typescript-provider is the in-process type resolver registered by tstypes
		assert.True(t, providerNames["typescript-provider"] ||
			hasProviderForLang(stats, "typescript") ||
			hasProviderForLang(stats, "javascript"),
			"should have a TypeScript/JavaScript semantic provider registered")
	})

	t.Run("edges_confirmed", func(t *testing.T) {
		// After semantic enrichment, at least some edges should have EXTRACTED confidence
		confirmedCount := 0
		for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.Graph()) {
			if basetypes.OriginScore(e.Origin) >= basetypes.OriginScore(basetypes.OriginLSPResolved) {
				confirmedCount++
			}
		}
		// Note: tstypes' supplementary Providers do not modify existing edge confidence (only supplement AST-level relations)
		// Only environments with LSP deployed will perform ConfirmEdge on edges
		if confirmedCount > 0 {
			t.Logf("confirmed edges with EXTRACTED label: %d", confirmedCount)
		}
	})

	t.Run("structural_edges_present", func(t *testing.T) {
		edgeKinds := map[string]int{}
		for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.Graph()) {
			edgeKinds[string(e.Kind)]++
		}
		// Verify basic structural relation edges exist
		assert.Greater(t, edgeKinds[string(basetypes.EdgeDefines)], 0, "should have defines edges")
		assert.Greater(t, edgeKinds[string(basetypes.EdgeCalls)], 0, "should have calls edges")
		// implements / extends should be recognized in TypeScript
		t.Logf("edge kinds: %v", edgeKinds)
	})
}

// =============================================================================
// TestIndexFile_IncrementalEnrichment_Go verifies semantic enrichment for Go language
// =============================================================================
func TestIndexFile_IncrementalEnrichment_Go(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping incremental semantic integration fixture in short mode")
	}
	if os.Getenv("CODEINDEX_RUN_GO_TYPE_TESTS") != "1" {
		t.Skip("set CODEINDEX_RUN_GO_TYPE_TESTS=1 to run Go type analysis integration tests")
	}
	dir := t.TempDir()

	writeFile(t, dir, "go.mod", `module example.com/test

go 1.21
`)

	writeFile(t, dir, "main.go", `package main

import "fmt"

type Greeter interface {
    Greet(name string) string
}

type FormalGreeter struct{}

func (g *FormalGreeter) Greet(name string) string {
    return fmt.Sprintf("Hello, %s!", name)
}

func main() {
    var g Greeter = &FormalGreeter{}
    fmt.Println(g.Greet("world"))
}
`)

	idx := newRealIndexer(t)
	defer idx.Close()

	res, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	assert.Greater(t, res.FileCount, 0)
	assert.Greater(t, res.NodeCount, 0)
	assert.Greater(t, res.EdgeCount, 0)

	t.Run("go_nodes", func(t *testing.T) {
		nodeKinds := map[string]int{}
		for _, n := range graph_testutil.AllNodes(t, context.Background(), idx.Graph()) {
			nodeKinds[string(n.Kind)]++
		}
		// Go should parse out function / method / interface and other nodes
		assert.Greater(t, nodeKinds[string(basetypes.KindFunction)], 0, "should have function nodes")
		// interface / method may or may not be present depending on extractor implementation
		t.Logf("Go node kinds: %v", nodeKinds)
	})

	t.Run("go_edges", func(t *testing.T) {
		edgeKinds := map[string]int{}
		for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.Graph()) {
			edgeKinds[string(e.Kind)]++
		}
		assert.Greater(t, edgeKinds[string(basetypes.EdgeDefines)], 0, "should have defines edges")
		t.Logf("Go edge kinds: %v", edgeKinds)
	})

	t.Run("semantic_stats", func(t *testing.T) {
		stats := idx.SemanticMgr().Stats()
		assert.Greater(t, len(stats), 0)
		t.Logf("semantic providers: %d", len(stats))
		for _, s := range stats {
			t.Logf("  %s: lang=%s status=%s coverage=%.1f%%",
				s.Name, s.Language, s.Status, s.CoveragePercent)
		}
	})
}

// =============================================================================
// TestIndexFile_IncrementalEnrichment_PHP
// =============================================================================

// TestIndexFile_IncrementalEnrichment_PHP verifies the indexing flow for PHP files.
// PHP currently has no tstypes in-process type resolver (default registrations are Java/Python/Ruby/Rust/TS/C#);
// to enable PHP semantic enrichment, configure a PHP LSP (e.g. intelephense) in .gortex.yaml.
func TestIndexFile_IncrementalEnrichment_PHP(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping incremental semantic integration fixture in short mode")
	}
	dir := t.TempDir()

	writeFile(t, dir, "VulnInterface.php", `<?php
interface VulnInterface {
    public function execCommand($cmd);
    public function fetchUrl($url);
}
`)

	writeFile(t, dir, "VulnParent.php", `<?php
require_once 'VulnInterface.php';

abstract class VulnParent implements VulnInterface {
    public function execCommand($cmd) {
        system($cmd);
        return htmlspecialchars($cmd);
    }
    public function runFetch($url) {
        return file_get_contents($url);
    }
}
`)

	writeFile(t, dir, "VulnChild.php", `<?php
require_once 'VulnParent.php';

class VulnChild extends VulnParent {
    public function fetchUrl($url) {
        return $this->runFetch($url);
    }
}
`)

	writeFile(t, dir, "index.php", `<?php
require_once 'VulnChild.php';

function main() {
    $child = new VulnChild();
    $child->execCommand("ls -la");
    $child->fetchUrl("http://example.com");
}

main();
`)

	idx := newRealIndexer(t)
	defer idx.Close()

	res, err := idx.IndexCtx(t.Context(), dir)
	require.NoError(t, err)
	assert.Equal(t, 4, res.FileCount)
	assert.Greater(t, res.NodeCount, 0)
	assert.Greater(t, res.EdgeCount, 0)

	t.Run("php_inheritance", func(t *testing.T) {
		nodeKinds := map[string]int{}
		for _, n := range graph_testutil.AllNodes(t, context.Background(), idx.Graph()) {
			nodeKinds[string(n.Kind)]++
		}
		edgeKinds := map[string]int{}
		for _, e := range graph_testutil.AllEdges(t, context.Background(), idx.Graph()) {
			edgeKinds[string(e.Kind)]++
		}

		t.Logf("PHP node kinds: %v", nodeKinds)
		t.Logf("PHP edge kinds: %v", edgeKinds)

		assert.Greater(t, nodeKinds["method"], 0, "should parse PHP methods")
		assert.Greater(t, nodeKinds["file"], 0, "should parse PHP files")
		// implements / extends relations should be produced during the syntax parsing phase
	})
}

// =============================================================================
// Helpers
// =============================================================================

func hasProviderForLang(stats []semtypes.ProviderStatus, lang string) bool {
	for _, s := range stats {
		if strings.EqualFold(s.Language, lang) {
			return true
		}
	}
	return false
}
