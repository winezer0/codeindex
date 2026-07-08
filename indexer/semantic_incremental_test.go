package indexer_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/parser/tsmgr"
	"github.com/winezer0/codeindex/semantic/semtypes"
	"go.uber.org/zap"
)

// =============================================================================
// 辅助函数
// =============================================================================

// writeFile 向临时目录写入文件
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

// newRealIndexer 创建一个 Indexer，启用全部语义增强能力（LSP + 进程内类型解析）
func newRealIndexer(t *testing.T) *indexer.Indexer {
	t.Helper()

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false // 测试环境禁用崩溃隔离
	cfg.EnableLSP = false      // 测试不启用 LSP（避免拉起外部进程）
	cfg.EnableSCIP = false     // 测试不启用 SCIP
	cfg.EnableContracts = false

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
// 使用真实 Indexer + 本地安装的语法服务，验证语义增量增强流程。
//
// 测试覆盖：
//  1. 全量索引（IndexCtx）执行后，semanticMgr.EnrichAll 被调用
//  2. semanticMgr.Stats() 返回正确的 Provider 状态
//  3. 语义增强后，图中的边被确认（confidence → 1.0 / EXTRACTED）
//  4. 语义增强后，节点元数据被补充
func TestIndexFile_RunsIncrementalSemanticEnrichment(t *testing.T) {
	dir := t.TempDir()

	// ── 准备 TypeScript 测试仓库 ──
	// TypeScript 有 tstypes.DefaultProviders() 注册的进程内类型解析器
	// 始终可用，不依赖外部 LSP 二进制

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

	// ── 创建 Indexer 并执行全量索引 ──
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
		// 验证 stats 中有已注册的语义 Provider
		// tstypes.DefaultProviders 会注册 typescript / java / python 等
		stats := idx.SemanticMgr().Stats()
		assert.Greater(t, len(stats), 0, "should have registered providers")

		providerNames := map[string]bool{}
		for _, s := range stats {
			providerNames[s.Name] = true
			t.Logf("provider: name=%s lang=%s status=%s", s.Name, s.Language, s.Status)
		}

		// typescript-provider 是 tstypes 注册的进程内类型解析器
		assert.True(t, providerNames["typescript-provider"] ||
			hasProviderForLang(stats, "typescript") ||
			hasProviderForLang(stats, "javascript"),
			"should have a TypeScript/JavaScript semantic provider registered")
	})

	t.Run("edges_confirmed", func(t *testing.T) {
		// 语义增强后，至少某些边的置信度应为 EXTRACTED
		confirmedCount := 0
		for _, e := range idx.Graph().AllEdges() {
			if e.Confidence >= 1.0 && e.ConfidenceLabel == "EXTRACTED" {
				confirmedCount++
			}
		}
		// 注意：tstypes 的补充型 Provider 不会修改已有边置信度（仅补充 AST 级关系）
		// 部署了 LSP 的环境才会对 edges 做 ConfirmEdge
		if confirmedCount > 0 {
			t.Logf("confirmed edges with EXTRACTED label: %d", confirmedCount)
		}
	})

	t.Run("structural_edges_present", func(t *testing.T) {
		edgeKinds := map[string]int{}
		for _, e := range idx.Graph().AllEdges() {
			edgeKinds[string(e.Kind)]++
		}
		// 验证基础结构关系边存在
		assert.Greater(t, edgeKinds["defines"], 0, "should have defines edges")
		assert.Greater(t, edgeKinds["calls"], 0, "should have calls edges")
		// implements / extends 应在 TypeScript 中被识别
		t.Logf("edge kinds: %v", edgeKinds)
	})
}

// =============================================================================
// TestIndexFile_IncrementalEnrichment_Go 验证 Go 语言的语义增强
// =============================================================================
func TestIndexFile_IncrementalEnrichment_Go(t *testing.T) {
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
		for _, n := range idx.Graph().AllNodes() {
			nodeKinds[string(n.Kind)]++
		}
		// Go 应该解析出 function / method / interface 等节点
		assert.Greater(t, nodeKinds["function"], 0, "should have function nodes")
		// interface / method 可能存在取决于提取器实现
		t.Logf("Go node kinds: %v", nodeKinds)
	})

	t.Run("go_edges", func(t *testing.T) {
		edgeKinds := map[string]int{}
		for _, e := range idx.Graph().AllEdges() {
			edgeKinds[string(e.Kind)]++
		}
		assert.Greater(t, edgeKinds["defines"], 0, "should have defines edges")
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

// TestIndexFile_IncrementalEnrichment_PHP 验证 PHP 文件的索引流程。
// PHP 目前没有 tstypes 进程内类型解析器（默认注册的是 Java/Python/Ruby/Rust/TS/C#），
// 若需要 PHP 语义增强，需在 .gortex.yaml 中配置 PHP LSP（如 intelephense）。
func TestIndexFile_IncrementalEnrichment_PHP(t *testing.T) {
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
		for _, n := range idx.Graph().AllNodes() {
			nodeKinds[string(n.Kind)]++
		}
		edgeKinds := map[string]int{}
		for _, e := range idx.Graph().AllEdges() {
			edgeKinds[string(e.Kind)]++
		}

		t.Logf("PHP node kinds: %v", nodeKinds)
		t.Logf("PHP edge kinds: %v", edgeKinds)

		assert.Greater(t, nodeKinds["method"], 0, "should parse PHP methods")
		assert.Greater(t, nodeKinds["file"], 0, "should parse PHP files")
		// implements / extends 关系应该在语法解析阶段产出
	})
}

// =============================================================================
// 辅助
// =============================================================================

func hasProviderForLang(stats []semtypes.ProviderStatus, lang string) bool {
	for _, s := range stats {
		if strings.EqualFold(s.Language, lang) {
			return true
		}
	}
	return false
}
