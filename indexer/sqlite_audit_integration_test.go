package indexer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/audit"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexer"
	"github.com/winezer0/codeindex/parser/tsmgr"
	"github.com/winezer0/codeindex/query"
	"go.uber.org/zap"
)

// 本测试演示完整的"索引 → SQLite 持久化 → 查询分析"链路：
//   1. 用真实 Indexer 解析含安全漏洞的 Go 示例代码
//   2. 数据持久化到 SQLite 文件
//   3. 用 query.Engine + AuditAdapter 进行方法流/数据流审计分析
//
// 示例代码包含的漏洞模式：
//   - 命令注入：HTTP handler 把用户输入直接传给 exec.Command
//   - 调用链：main → ServeHTTP → RunCommand → exec.Command
//
// 这是 §11 落地顺序步骤6（query/auditAdapter）的端到端集成验证。

const vulnerableGoSrc = `package main

import (
	"net/http"
	"os/exec"
)

// RunCommand 执行外部命令（危险：cmd 参数未净化）
func RunCommand(cmd string) error {
	c := exec.Command("sh", "-c", cmd)
	return c.Run()
}

// ServeHTTP 处理 HTTP 请求，把查询参数传给 RunCommand
func ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userInput := r.URL.Query().Get("cmd")
	RunCommand(userInput)
}

func main() {
	http.HandleFunc("/run", ServeHTTP)
	http.ListenAndServe(":8080", nil)
}
`

// newSqliteIndexer 创建使用 SQLite 持久化的 Indexer，返回 dbPath 供后续查询。
func newSqliteIndexer(t *testing.T) (idx *indexer.Indexer, dbPath string) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath = filepath.Join(tmpDir, "vuln-audit.sqlite")

	store, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err, "open sqlite store")
	t.Cleanup(func() { store.Close() })

	reg := tsmgr.NewRegistry()
	reg.RegisterAll()

	cfg := indexer.DefaultConfig()
	cfg.CrashIsolation = false
	cfg.EnableLSP = false
	cfg.EnableSCIP = false
	cfg.EnableContracts = false

	logger := zap.NewNop()
	idx, err = indexer.New(store, reg, cfg, logger)
	require.NoError(t, err, "create indexer")
	t.Cleanup(func() { idx.Close() })
	return idx, dbPath
}

// TestSqliteIndexer_AuditAnalysis 端到端：索引 → SQLite → 查询审计。
func TestSqliteIndexer_AuditAnalysis(t *testing.T) {
	// ── 1. 准备含漏洞的 Go 测试仓库 ──
	dir := t.TempDir()
	writeFile(t, dir, "vuln/main.go", vulnerableGoSrc)
	writeFile(t, dir, "go.mod", "module vuln\n\ngo 1.21\n")

	// ── 2. 索引并持久化到 SQLite ──
	idx, dbPath := newSqliteIndexer(t)
	res, err := idx.IndexCtx(context.Background(), dir)
	require.NoError(t, err, "index should succeed")
	require.NotNil(t, res)
	t.Logf("索引完成: files=%d nodes=%d edges=%d duration=%dms",
		res.FileCount, res.NodeCount, res.EdgeCount, res.DurationMs)

	// ── 3. 验证 SQLite 文件已生成 ──
	info, err := os.Stat(dbPath)
	require.NoError(t, err, "sqlite 文件应存在")
	assert.Greater(t, info.Size(), int64(0), "sqlite 文件不应为空")
	t.Logf("SQLite 文件: %s (%d bytes)", dbPath, info.Size())

	// ── 4. 重新打开 SQLite 用于查询（模拟独立查询进程）──
	queryStore, err := graph_sqlite.Open(dbPath)
	require.NoError(t, err, "reopen sqlite for query")
	defer queryStore.Close()

	t.Logf("查询端统计: nodes=%d edges=%d", queryStore.NodeCount(), queryStore.EdgeCount())

	engine := query.New(queryStore)
	adapter := query.NewAuditAdapter(engine)

	t.Run("节点解析", func(t *testing.T) {
		// RunCommand 应可按名/限定名解析
		n, err := adapter.ResolveNode("RunCommand")
		require.NoError(t, err)
		assert.Equal(t, "RunCommand", n.Name)
		t.Logf("解析 RunCommand: id=%s file=%s:%d", n.ID, n.FilePath, n.StartLine)
	})

	t.Run("方法流_谁调用了危险函数", func(t *testing.T) {
		// 危险函数 exec.Command 的被调用信息：应找到 RunCommand
		// exec.Command 的限定名形式为 os/exec.Command
		callers, err := adapter.FindCallers("exec.Command", audit.FindOptions{MaxDepth: 3})
		require.NoError(t, err)
		t.Logf("exec.Command 的调用方数量: %d", len(callers))
		// 至少应找到 RunCommand 调用了 exec.Command
		assert.NotEmpty(t, callers, "应能查到 exec.Command 的调用方")
	})

	t.Run("方法流_调用链_main到exec", func(t *testing.T) {
		// 调用链：ServeHTTP → RunCommand → exec.Command
		paths, err := adapter.FindCallChain("ServeHTTP", "exec.Command", audit.FindOptions{MaxDepth: 5})
		require.NoError(t, err)
		t.Logf("ServeHTTP→exec.Command 路径数: %d", len(paths))
		// 名称关联 + 准确度优先：即使类型不全，名称匹配应能建链
		assert.NotEmpty(t, paths, "应找到 ServeHTTP 到 exec.Command 的调用路径")
		if len(paths) > 0 {
			p := paths[0]
			t.Logf("  路径节点序列: %s", pathNodeNames(p))
			t.Logf("  路径边准确度: %s", pathEdgeTiers(p))
		}
	})

	t.Run("规则驱动审计_命令注入", func(t *testing.T) {
		// 用 CallFlowRule 描述：查 ServeHTTP 是否可达 exec.Command
		rule := audit.CallFlowRule{
			Name:      "cmd-injection-reachability",
			Seed:      "ServeHTTP",
			Direction: "forward",
			Target:    "exec.Command",
			MaxDepth:  5,
		}
		result, err := adapter.MatchCallFlow(rule)
		require.NoError(t, err)
		assert.True(t, result.Hit, "ServeHTTP 应可达 exec.Command")
		if result.Path != nil {
			t.Logf("规则命中: %s, 路径长度=%d跳", rule.Name, len(result.Path.Edges))
		}
	})

	t.Run("批量规则审计", func(t *testing.T) {
		rules := []audit.CallFlowRule{
			{Name: "r1", Seed: "ServeHTTP", Direction: "forward", Target: "exec.Command", MaxDepth: 5},
			{Name: "r2", Seed: "main", Direction: "forward", Target: "RunCommand", MaxDepth: 5},
			{Name: "r3", Seed: "ServeHTTP", Direction: "forward", Target: "不存在", MaxDepth: 5},
		}
		report, err := adapter.MatchCallFlows(rules)
		require.NoError(t, err)
		require.Len(t, report.Results, 3)
		assert.True(t, report.Results[0].Hit, "r1 ServeHTTP→exec.Command 应命中")
		assert.NotEmpty(t, report.Findings, "应产出审计发现")
		t.Logf("批量审计: 命中%d条, 发现%d条",
			countHits(report.Results), len(report.Findings))
	})

	t.Run("连通性报告", func(t *testing.T) {
		r, err := adapter.ConnectivityReport()
		require.NoError(t, err)
		t.Logf("连通性: nodes=%d edges=%d orphan=%d unresolved_kinds=%v",
			r.TotalNodes, r.TotalEdges, r.OrphanNodes, r.UnresolvedByKind)
		assert.Greater(t, r.TotalNodes, 0)
		assert.Greater(t, r.TotalEdges, 0)
	})

	t.Run("入口点与热点", func(t *testing.T) {
		entries, err := adapter.FindEntryPoints(audit.FindOptions{MaxNodes: 20})
		require.NoError(t, err)
		t.Logf("入口点数量: %d", len(entries))

		hot, err := adapter.FindHotspots(5, audit.FindOptions{})
		require.NoError(t, err)
		t.Logf("热点 top5: %s", nodeNames(hot))
	})
}

// 辅助：提取路径节点名序列
func pathNodeNames(p audit.AuditPath) string {
	names := make([]string, 0, len(p.Nodes))
	for _, n := range p.Nodes {
		names = append(names, n.Name)
	}
	return joinStrings(names, " → ")
}

// 辅助：提取路径边准确度序列
func pathEdgeTiers(p audit.AuditPath) string {
	tiers := make([]string, 0, len(p.Edges))
	for _, e := range p.Edges {
		tier := e.Tier
		if tier == "" {
			tier = "?"
		}
		tiers = append(tiers, string(e.Kind)+":"+tier)
	}
	return joinStrings(tiers, " → ")
}

// 辅助：节点名序列
func nodeNames(ns []audit.AuditNode) string {
	names := make([]string, 0, len(ns))
	for _, n := range ns {
		names = append(names, n.Name)
	}
	return joinStrings(names, ", ")
}

// 辅助：统计命中数
func countHits(results []audit.RuleResult) int {
	hits := 0
	for _, r := range results {
		if r.Hit {
			hits++
		}
	}
	return hits
}

// 辅助：字符串连接（避免引入 strings 包到测试断言）
func joinStrings(ss []string, sep string) string {
	if len(ss) == 0 {
		return ""
	}
	out := ss[0]
	for _, s := range ss[1:] {
		out += sep + s
	}
	return out
}
