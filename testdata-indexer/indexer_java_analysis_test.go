package testdata_indexer_test

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/indexer3"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/tsmgr"
	"go.uber.org/zap"
)

// indexerJavaAnalyze 执行 IndexCtx 全流程后收集边，返回所有边的分类统计和明细。
func indexerJavaAnalyze(t *testing.T, absRoot string) (allEdges []*basetypes.Edge, nodes []*basetypes.Node) {
	t.Helper()

	g := graph_memory.New()
	logger := zap.NewNop()
	cfg := indexer3.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableContracts = false
	cfg.MaxWorkers = 1
	cfg.RepoPrefix = ""

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	idx, err := indexer3.New(g, reg, cfg, logger)
	require.NoError(t, err)
	defer func() { _ = idx.Close() }()

	res, err := idx.IndexCtx(t.Context(), absRoot)
	require.NoError(t, err)
	require.NotNil(t, res)

	t.Logf("IndexCtx result: files=%d nodes=%d edges=%d failed=%d skipped=%d",
		res.FileCount, res.NodeCount, res.EdgeCount, len(res.FailedFiles), res.SkippedFiles)

	return idx.Graph().AllEdges(), idx.Graph().AllNodes()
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

// TestIndexer_Java_CallGraph 运行 IndexCtx 全流程分析 Java testdata，
// 输出所有边的分类统计和解析结果，不做硬断言（仅记录分析发现）。
func TestIndexer_Java_CallGraph(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".."))
	require.NoError(t, err)
	absRoot := filepath.Join(repoRoot, "testdata", "java")

	edges, _ := indexerJavaAnalyze(t, absRoot)

	t.Log("=== 所有边分类统计 ===")
	indexerDumpEdges(t, edges)

	byKind := indexerClassifyEdges(edges)
	calls := byKind["calls"]

	// ---- 逐条分析每个 call 边 ----
	t.Log("")
	t.Log("=== 关键调用边分析 ===")
	type callAnalysis struct {
		label        string
		sourceFile   string
		line         int
		targetMethod string
		expected     string // 从源代码推断的预期目标
	}

	callsByLine := make(map[string][]*basetypes.Edge)
	for _, e := range calls {
		key := indexerCallLineKey(e.SourceFile, e.Line)
		callsByLine[key] = append(callsByLine[key], e)
	}

	analyses := []callAnalysis{
		// Main.java:5 — Main.main 调用 FuncCall.runByInterface (static)
		{label: "Main.main -> FuncCall.runByInterface", sourceFile: "Main.java", line: 5, expected: "runByInterface"},
		// CmdController.java:14 — CmdController.exec 调用 "impl".equals(mode)
		{label: "CmdController.exec -> String.equals", sourceFile: "cmd_exec/CmdController.java", line: 14, expected: "equals"},
		// CmdController.java:15 — CmdController.exec 调用 funcCall.runByInterface
		{label: "CmdController.exec -> FuncCall.runByInterface", sourceFile: "cmd_exec/CmdController.java", line: 15, expected: "runByInterface"},
		// CmdController.java:17 — CmdController.exec 调用 funcCall.runByChild
		{label: "CmdController.exec -> FuncCall.runByChild", sourceFile: "cmd_exec/CmdController.java", line: 17, expected: "runByChild"},
		// FuncCall.java:9 — FuncCall.runByChild 调用 new VulnChild().run()
		{label: "FuncCall.runByChild -> VulnChild.run", sourceFile: "FuncCall.java", line: 9, expected: "VulnChild"},
		// FuncCall.java:14 — FuncCall.runByInterface 调用 runner.run() (接口调度)
		{label: "FuncCall.runByInterface -> runner.run", sourceFile: "FuncCall.java", line: 14, expected: "run"},
		// InterfaceImpl.java:9 — InterfaceImpl.run 调用 exec() (继承自 VulnParent)
		{label: "InterfaceImpl.run -> VulnParent.exec", sourceFile: "cmd_exec/InterfaceImpl.java", line: 9, expected: "VulnParent"},
		// VulnChild.java:5 — VulnChild.run 调用 exec() (继承自 VulnParent)
		{label: "VulnChild.run -> VulnParent.exec", sourceFile: "common/VulnChild.java", line: 5, expected: "VulnParent"},
		// VulnParent.java:6 — VulnParent.exec 调用 Runtime.getRuntime().exec()
		{label: "VulnParent.exec -> Runtime.getRuntime", sourceFile: "common/VulnParent.java", line: 6, targetMethod: "getRuntime", expected: "Runtime.getRuntime"},
		{label: "VulnParent.exec -> Runtime.exec", sourceFile: "common/VulnParent.java", line: 6, targetMethod: "exec", expected: "Runtime.exec"},
		// Application.java:9 — Application.main 调用 SpringApplication.run()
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

	// ---- 总结 ----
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
