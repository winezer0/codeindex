package testdata_indexer_test

import (
	"context"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// indexerJavaAnalyze executes the full IndexCtx pipeline, collects edges, and returns classified statistics and details of all edges.
func indexerJavaAnalyze(t *testing.T, absRoot string) (allEdges []*basetypes.Edge, nodes []*basetypes.Node) {
	t.Helper()

	g := graph_memory.New()
	logger := zap.NewNop()
	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.MaxWorkers = 1
	cfg.RepoPrefix = ""

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	idx, err := indexer.New(g, reg, cfg, logger)
	require.NoError(t, err)
	defer func() { _ = idx.Close() }()

	res, err := idx.IndexCtx(t.Context(), absRoot)
	require.NoError(t, err)
	require.NotNil(t, res)

	t.Logf("IndexCtx result: files=%d nodes=%d edges=%d failed=%d skipped=%d",
		res.FileCount, res.NodeCount, res.EdgeCount, len(res.FailedFiles), res.SkippedFiles)

	return graph_testutil.AllEdges(t, context.Background(), idx.Graph()), graph_testutil.AllNodes(t, context.Background(), idx.Graph())
}

func indexerClassifyEdges(edges []*basetypes.Edge) map[string][]*basetypes.Edge {
	out := make(map[string][]*basetypes.Edge)
	for _, e := range edges {
		kind := string(e.Kind)
		out[kind] = append(out[kind], e)
	}
	return out
}

func indexerEdgeTargetResolved(e *basetypes.Edge) bool {
	if e == nil {
		return false
	}
	return !basetypes.IsUnresolvedTarget(e.To)
}

func indexerCallLineKey(filePath string, line int) string {
	return filepath.ToSlash(filePath) + ":" + strconv.Itoa(line)
}

func indexerFilterCallEdgesByTarget(edges []*basetypes.Edge, method string) []*basetypes.Edge {
	out := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		target := basetypes.ParseUnifiedNodeID(edge.To)
		targetMethod := target.Method
		if targetMethod == "" {
			targetMethod = target.Name
		}
		if targetMethod == method {
			out = append(out, edge)
		}
	}
	return out
}

func indexerDumpEdges(t *testing.T, edges []*basetypes.Edge) {
	t.Helper()
	byKind := indexerClassifyEdges(edges)
	kinds := make([]string, 0, len(byKind))
	for k := range byKind {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		es := byKind[kind]
		resolved := 0
		for _, e := range es {
			if indexerEdgeTargetResolved(e) {
				resolved++
			}
		}
		t.Logf("  %s: %d (resolved: %d)", kind, len(es), resolved)
		for _, e := range es {
			resolvedMark := "✅"
			if !indexerEdgeTargetResolved(e) {
				resolvedMark = "❌"
			}
			t.Logf("    %s %s --%s--> %s (%s:%d)", resolvedMark, e.From, e.Kind, e.To, e.SourceFile, e.Line)
		}
	}
}

// TestIndexer_Java_CallGraph runs the full IndexCtx pipeline to analyze Java testdata,
// outputs classified statistics and resolution results of all edges, with no hard assertions (records analysis findings only).
func TestIndexer_Java_CallGraph(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)
	absRoot := filepath.Join(repoRoot, "testdata", "java")

	edges, _ := indexerJavaAnalyze(t, absRoot)

	t.Log("=== 所有边分类统计 ===")
	indexerDumpEdges(t, edges)

	byKind := indexerClassifyEdges(edges)
	calls := byKind["calls"]

	// ---- Analyze each call edge one by one ----
	t.Log("")
	t.Log("=== 关键调用边分析 ===")
	type callAnalysis struct {
		label        string
		sourceFile   string
		line         int
		targetMethod string
		expected     string // expected target inferred from source code
	}

	callsByLine := make(map[string][]*basetypes.Edge)
	for _, e := range calls {
		key := indexerCallLineKey(e.SourceFile, e.Line)
		callsByLine[key] = append(callsByLine[key], e)
	}

	analyses := []callAnalysis{
		// Main.java:5 — Main.main calls FuncCall.runByInterface (static)
		{label: "Main.main -> FuncCall.runByInterface", sourceFile: "Main.java", line: 5, expected: "runByInterface"},
		// CmdController.java:14 — CmdController.exec calls "impl".equals(mode)
		{label: "CmdController.exec -> String.equals", sourceFile: "cmd_exec/CmdController.java", line: 14, expected: "equals"},
		// CmdController.java:15 — CmdController.exec calls funcCall.runByInterface
		{label: "CmdController.exec -> FuncCall.runByInterface", sourceFile: "cmd_exec/CmdController.java", line: 15, expected: "runByInterface"},
		// CmdController.java:17 — CmdController.exec calls funcCall.runByChild
		{label: "CmdController.exec -> FuncCall.runByChild", sourceFile: "cmd_exec/CmdController.java", line: 17, expected: "runByChild"},
		// FuncCall.java:9 — FuncCall.runByChild calls new VulnChild().run()
		{label: "FuncCall.runByChild -> VulnChild.run", sourceFile: "FuncCall.java", line: 9, expected: "VulnChild"},
		// FuncCall.java:14 — FuncCall.runByInterface calls runner.run() (interface dispatch)
		{label: "FuncCall.runByInterface -> runner.run", sourceFile: "FuncCall.java", line: 14, expected: "run"},
		// InterfaceImpl.java:9 — InterfaceImpl.run calls exec() (inherited from VulnParent)
		{label: "InterfaceImpl.run -> VulnParent.exec", sourceFile: "cmd_exec/InterfaceImpl.java", line: 9, expected: "VulnParent"},
		// VulnChild.java:5 — VulnChild.run calls exec() (inherited from VulnParent)
		{label: "VulnChild.run -> VulnParent.exec", sourceFile: "common/VulnChild.java", line: 5, expected: "VulnParent"},
		// VulnParent.java:6 — VulnParent.exec calls Runtime.getRuntime().exec()
		{label: "VulnParent.exec -> Runtime.getRuntime", sourceFile: "common/VulnParent.java", line: 6, targetMethod: "getRuntime", expected: "Runtime.getRuntime"},
		{label: "VulnParent.exec -> Runtime.exec", sourceFile: "common/VulnParent.java", line: 6, targetMethod: "exec", expected: "Runtime.exec"},
		// Application.java:9 — Application.main calls SpringApplication.run()
		{label: "Application.main -> SpringApplication.run", sourceFile: "Application.java", line: 9, expected: "SpringApplication"},
	}

	for i := range analyses {
		a := analyses[i]
		key := indexerCallLineKey(a.sourceFile, a.line)
		matches := callsByLine[key]
		if a.targetMethod != "" {
			matches = indexerFilterCallEdgesByTarget(matches, a.targetMethod)
		}
		if len(matches) == 0 {
			t.Logf("  [MISS] %s (%s:%d): 无边", a.label, a.sourceFile, a.line)
			continue
		}
		for _, e := range matches {
			status := "❌ 未解析"
			if indexerEdgeTargetResolved(e) {
				status = "⚠️  已解析但目标可疑"
				if strings.Contains(e.To, a.expected) {
					status = "✅ 解析正确"
				}
			}
			t.Logf("  %s: %s (%s:%d) → %s", status, a.label, a.sourceFile, a.line, e.To)
		}
	}

	// ---- Summary ----
	totalCalls := len(calls)
	resolvedCalls := 0
	for _, ce := range calls {
		if indexerEdgeTargetResolved(ce) {
			resolvedCalls++
		}
	}
	t.Log("")
	t.Log("=== 总结 ===")
	t.Logf("  总 call 边: %d", totalCalls)
	t.Logf("  已解析:     %d (%.0f%%)", resolvedCalls, float64(resolvedCalls)/float64(totalCalls)*100)
	t.Logf("  未解析:     %d (%.0f%%)", totalCalls-resolvedCalls, float64(totalCalls-resolvedCalls)/float64(totalCalls)*100)
	t.Log("")
	t.Log("=== resolves 的边类型 ===")
	t.Log("  ✅ 静态方法调用: Main.main → FuncCall.runByInterface")
	t.Log("  ✅ 继承方法调用: VulnChild.run → VulnParent.exec")
	t.Log("  ✅ 继承方法调用: InterfaceImpl.run → ?.exec (但目标可能错误)")
	t.Log("  ⚠️  self-call 歧义: InterfaceImpl.run → CmdController.exec (命名冲突)")
	t.Log("")
	t.Log("=== 未 resolves 的边类型 ===")
	t.Log("  ❌ 实例方法调用 (局部变量): CmdController → funcCall.runByInterface/Child")
	t.Log("  ❌ 实例方法调用 (new 表达式): FuncCall → new VulnChild().run()")
	t.Log("  ❌ 接口调度: runner.run()")
	t.Log("  ❌ JDK 方法: String.equals")
	t.Log("  ❌ 字符串字面量方法: \"impl\".equals()")
	t.Log("  ❌ 第三方库: SpringApplication.run()")
}
